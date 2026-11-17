import { fetchEventSource, EventStreamContentType } from '@microsoft/fetch-event-source';
import {
  SSEClientConfig,
  SSEConnectionState,
  SSEEventData,
  SSEBatchEventData,
  SSEHeartbeatData,
  SSEConnectedData,
  TriggerEvent,
  TriggerBatchEvent,
} from '../../domain/entities/SSEEvent';
import { useAuthStore } from '../../presentation/stores/authStore';
import { API_CONFIG } from '../../shared/constants/config';

// Map API response (snake_case) to domain model (camelCase)
export const mapEventToDomain = (data: SSEEventData): TriggerEvent => ({
  triggerId: data.trigger_id,
  eventTime: data.event_time,
  metadata: data.metadata,
  source: {
    type: data.source.type,
    accountId: data.source.account_id,
    authType: data.source.auth_type,
    clientId: data.source.client_id,
  },
});

// Map batch event API response (snake_case) to domain model (camelCase)
export const mapBatchEventToDomain = (data: SSEBatchEventData): TriggerBatchEvent => ({
  id: data.id,
  triggerId: data.trigger_id,
  eventCount: data.event_count,
  eventTime: data.event_time,
  source: {
    type: data.source.type,
    accountId: data.source.account_id,
    authType: data.source.auth_type,
    clientId: data.source.client_id,
  },
});

// Default configuration values
const DEFAULT_CONFIG = {
  maxRetries: 10,
  initialRetryDelay: 1000,
  maxRetryDelay: 30000,
};

// Internal config type with optional triggerId/triggerSlug/owner but required callbacks
type InternalSSEClientConfig = Required<Omit<SSEClientConfig, 'triggerId' | 'triggerSlug' | 'owner'>> & Pick<SSEClientConfig, 'triggerId' | 'triggerSlug' | 'owner'>;

// Custom error class to signal that we should stop retrying
class FatalError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'FatalError';
  }
}

// Raised from onclose so fetchEventSource routes a server-side close through onerror (backoff + retry cap)
class ServerClosedError extends Error {
  constructor() {
    super('Stream closed by server');
    this.name = 'ServerClosedError';
  }
}

export class SSEClient {
  private abortController: AbortController | null = null;
  private config: InternalSSEClientConfig;
  private retryCount = 0;
  private connectionState: SSEConnectionState = SSEConnectionState.DISCONNECTED;
  private lastEventId: string | null = null;
  private isManualDisconnect = false;
  // Set when the server closed the stream, consumed by the next successful connection
  private closedByServer = false;

  constructor(config: SSEClientConfig) {
    this.config = {
      ...DEFAULT_CONFIG,
      onEvent: config.onEvent ?? (() => {}),
      onBatchEvent: config.onBatchEvent ?? (() => {}),
      onHeartbeat: config.onHeartbeat ?? (() => {}),
      onConnected: config.onConnected ?? (() => {}),
      onStateChange: config.onStateChange ?? (() => {}),
      onReconnected: config.onReconnected ?? (() => {}),
      onError: config.onError ?? (() => {}),
      ...config,
    };
  }

  private buildUrl(): string {
    const baseUrl = API_CONFIG.BASE_URL;
    let path: string;

    switch (this.config.endpoint) {
      case 'stream':
        path = '/events/stream';
        break;
      case 'stream/{id}':
        if (!this.config.triggerId) {
          throw new Error('triggerId is required for stream/{id} endpoint');
        }
        path = `/events/stream/${this.config.triggerId}`;
        break;
      case 'public/stream/{id}':
        if (!this.config.triggerId) {
          throw new Error('triggerId is required for public/stream/{id} endpoint');
        }
        path = `/public/events/stream/${this.config.triggerId}`;
        break;
      case 'public/stream/trigger/{slug}':
        if (!this.config.triggerSlug) {
          throw new Error('triggerSlug is required for public/stream/trigger/{slug} endpoint');
        }
        path = `/public/events/stream/trigger/${this.config.triggerSlug}`;
        break;
      default:
        throw new Error(`Unknown endpoint: ${this.config.endpoint}`);
    }

    // Use window.location.origin as base for relative URLs
    const url = new URL(`${baseUrl}${path}`, window.location.origin);

    // The authenticated all-events stream is scoped to the active workspace.
    if (this.config.endpoint === 'stream' && this.config.owner) {
      url.searchParams.set('owner', this.config.owner);
    }

    // Add last event ID for resumption after reconnection
    if (this.lastEventId) {
      url.searchParams.set('lastEventId', this.lastEventId);
    }

    if (import.meta.env.DEV) console.log('[SSE] Connecting to URL:', url.toString());

    return url.toString();
  }

  private setConnectionState(state: SSEConnectionState): void {
    if (this.connectionState !== state) {
      this.connectionState = state;
      this.config.onStateChange(state);
    }
  }

  private calculateRetryDelay(): number {
    // Exponential backoff with jitter
    const exponentialDelay = Math.min(
      this.config.initialRetryDelay * Math.pow(2, this.retryCount),
      this.config.maxRetryDelay
    );
    // Add random jitter (0-25% of delay) to prevent thundering herd
    const jitter = exponentialDelay * Math.random() * 0.25;
    return exponentialDelay + jitter;
  }

  private handleConnected(data: SSEConnectedData): void {
    this.retryCount = 0; // Reset retry count on successful connection
    this.setConnectionState(SSEConnectionState.CONNECTED);
    this.config.onConnected(data);
    if (this.closedByServer) {
      this.closedByServer = false;
      this.config.onReconnected();
    }
  }

  connect(): void {
    // Cleanup existing connection
    if (this.abortController) {
      this.abortController.abort();
      this.abortController = null;
    }

    this.isManualDisconnect = false;
    this.setConnectionState(SSEConnectionState.CONNECTING);
    this.abortController = new AbortController();

    const url = this.buildUrl();

    // Build headers - use Authorization header instead of query param
    const headers: Record<string, string> = {
      'Accept': 'text/event-stream',
    };

    // Add auth token for authenticated endpoints (via Authorization header)
    const isPublicEndpoint = this.config.endpoint === 'public/stream/{id}' || this.config.endpoint === 'public/stream/trigger/{slug}';
    if (!isPublicEndpoint) {
      const token = useAuthStore.getState().accessToken;
      if (token) {
        headers['Authorization'] = `Bearer ${token}`;
      }
    }

    fetchEventSource(url, {
      method: 'GET',
      headers,
      signal: this.abortController.signal,
      credentials: 'include',
      openWhenHidden: true, // Keep connection open when tab is hidden

      onopen: async (response) => {
        if (response.ok && response.headers.get('content-type')?.includes(EventStreamContentType)) {
          // Connection established, wait for 'connected' event
          if (import.meta.env.DEV) console.log('[SSE] Connection opened');
          return;
        }

        if (response.status === 401) {
          // Don't retry on auth errors
          throw new FatalError('Unauthorized - please login again');
        }

        if (response.status === 403) {
          throw new FatalError('Forbidden - you do not have access to this resource');
        }

        throw new Error(`Failed to connect: ${response.status} ${response.statusText}`);
      },

      onmessage: (event) => {
        // Store last event ID for resumption
        if (event.id) {
          this.lastEventId = event.id;
        }

        // Ignore empty messages (keep-alive, comments, etc.)
        if (!event.data || event.data.trim() === '') {
          return;
        }

        // Handle different event types based on the event field
        try {
          const data = JSON.parse(event.data);

          switch (event.event) {
            case 'connected':
              this.handleConnected(data as SSEConnectedData);
              break;

            case 'heartbeat':
              this.config.onHeartbeat(data as SSEHeartbeatData);
              break;

            case 'event':
              // Check data.type as backend may send batch_event with event: event SSE field
              if (data.type === 'batch_event') {
                this.config.onBatchEvent(data as SSEBatchEventData);
              } else {
                this.config.onEvent(data as SSEEventData);
              }
              break;

            case 'batch_event':
              this.config.onBatchEvent(data as SSEBatchEventData);
              break;

            default:
              // Handle message event (default when no event type specified)
              if (data.type === 'connected') {
                this.handleConnected(data as SSEConnectedData);
              } else if (data.type === 'heartbeat') {
                this.config.onHeartbeat(data as SSEHeartbeatData);
              } else if (data.type === 'event') {
                this.config.onEvent(data as SSEEventData);
              } else if (data.type === 'batch_event') {
                this.config.onBatchEvent(data as SSEBatchEventData);
              } else {
                if (import.meta.env.DEV) console.log('[SSE] Unknown message type:', data);
              }
          }
        } catch (err) {
          console.error('[SSE] Failed to parse message:', err, 'Raw data:', event.data);
        }
      },

      onerror: (err) => {
        // Don't retry if manually disconnected
        if (this.isManualDisconnect) {
          throw err; // Stop retrying
        }

        // Don't retry on fatal errors (auth, etc.)
        if (err instanceof FatalError) {
          console.error('[SSE] Fatal error:', err.message);
          this.setConnectionState(SSEConnectionState.ERROR);
          this.config.onError(err);
          throw err; // Stop retrying
        }

        // Check if max retries exceeded
        if (this.retryCount >= this.config.maxRetries) {
          console.error('[SSE] Max retries reached, giving up');
          this.setConnectionState(SSEConnectionState.ERROR);
          this.config.onError(new Error('Max reconnection attempts reached'));
          throw err; // Stop retrying
        }

        // Calculate delay and schedule retry
        const delay = this.calculateRetryDelay();
        if (import.meta.env.DEV) console.log(
          `[SSE] Reconnecting in ${Math.round(delay)}ms (attempt ${this.retryCount + 1}/${this.config.maxRetries})`
        );

        this.setConnectionState(SSEConnectionState.RECONNECTING);
        this.retryCount++;

        // Return the delay to tell fetchEventSource when to retry
        return delay;
      },

      onclose: () => {
        if (!this.isManualDisconnect) {
          if (import.meta.env.DEV) console.log('[SSE] Connection closed by server');
          this.closedByServer = true;
          // Throwing hands the close to onerror, which applies the shared backoff and retry cap
          throw new ServerClosedError();
        }
      },
    }).catch((err) => {
      // Only log non-abort errors
      if (err.name !== 'AbortError') {
        console.error('[SSE] Connection error:', err);
      }
    });
  }

  disconnect(): void {
    this.isManualDisconnect = true;
    this.closedByServer = false;

    // Abort the fetch request
    if (this.abortController) {
      this.abortController.abort();
      this.abortController = null;
    }

    this.setConnectionState(SSEConnectionState.DISCONNECTED);
    this.retryCount = 0;
    this.lastEventId = null;
  }

  getState(): SSEConnectionState {
    return this.connectionState;
  }

  // Force reconnect (useful after token refresh)
  reconnect(): void {
    this.retryCount = 0;
    this.lastEventId = null;
    this.disconnect();
    // Small delay to ensure disconnect completes
    setTimeout(() => {
      this.connect();
    }, 100);
  }
}

// Factory functions for different SSE endpoints
export const createSSEClient = {
  // Stream all events (authenticated)
  allEvents: (config: Omit<SSEClientConfig, 'endpoint' | 'triggerId' | 'triggerSlug'>) =>
    new SSEClient({ ...config, endpoint: 'stream' }),

  // Stream events for specific trigger (authenticated)
  triggerEvents: (triggerId: string, config: Omit<SSEClientConfig, 'endpoint' | 'triggerId' | 'triggerSlug'>) =>
    new SSEClient({ ...config, endpoint: 'stream/{id}', triggerId }),

  // Stream public events for specific trigger by ID (no auth)
  publicTriggerEvents: (triggerId: string, config: Omit<SSEClientConfig, 'endpoint' | 'triggerId' | 'triggerSlug'>) =>
    new SSEClient({ ...config, endpoint: 'public/stream/{id}', triggerId }),

  // Stream public events for specific trigger by slug (no auth)
  publicTriggerEventsBySlug: (slug: string, config: Omit<SSEClientConfig, 'endpoint' | 'triggerId' | 'triggerSlug'>) =>
    new SSEClient({ ...config, endpoint: 'public/stream/trigger/{slug}', triggerSlug: slug }),
};
