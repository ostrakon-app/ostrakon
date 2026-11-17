// SSE Event Types - aligned with backend SSE message format

export type SSEEventType = 'event' | 'batch_event' | 'heartbeat' | 'connected';

// Event data (when event type === 'event')
export interface SSEEventData {
  type: 'event';
  trigger_id: string;
  event_time: string;
  metadata: Record<string, unknown>;
  source: {
    type: 'authenticated' | 'public';
    account_id: string;
    auth_type?: 'api_key' | 'jwt';
    client_id?: string; // emitting web tab, JWT events only
  };
}

// Batch event data (when event type === 'batch_event')
export interface SSEBatchEventData {
  id: string;
  type: 'batch_event';
  trigger_id: string;
  event_count: number;
  event_time: string;
  source: {
    type: 'authenticated' | 'public';
    account_id?: string; // Optional for public events
    auth_type?: 'api_key' | 'jwt'; // Optional auth type
    client_id?: string; // emitting web tab, JWT events only
  };
}

// Heartbeat data (when event type === 'heartbeat')
export interface SSEHeartbeatData {
  type: 'heartbeat';
  timestamp: string;
}

// Connected data (when event type === 'connected')
export interface SSEConnectedData {
  client_id: string;
  subscriptions: string[];
}

// Connection state enum
export enum SSEConnectionState {
  CONNECTING = 'connecting',
  CONNECTED = 'connected',
  DISCONNECTED = 'disconnected',
  RECONNECTING = 'reconnecting',
  ERROR = 'error',
}

// SSE client configuration
export interface SSEClientConfig {
  endpoint: 'stream' | 'stream/{id}' | 'public/stream/{id}' | 'public/stream/trigger/{slug}';
  triggerId?: string;
  triggerSlug?: string;
  /** Owner workspace filter for the authenticated all-events stream: 'personal' or 'tenant:<id>'. */
  owner?: string;
  onEvent?: (data: SSEEventData) => void;
  onBatchEvent?: (data: SSEBatchEventData) => void;
  onHeartbeat?: (data: SSEHeartbeatData) => void;
  onConnected?: (data: SSEConnectedData) => void;
  onStateChange?: (state: SSEConnectionState) => void;
  onError?: (error: Error) => void;
  /** Fired once when the stream is back after a server-side close (not on initial connect or plain error retries). */
  onReconnected?: () => void;
  maxRetries?: number;
  initialRetryDelay?: number;
  maxRetryDelay?: number;
}

// Mapped domain event (camelCase)
export interface TriggerEvent {
  triggerId: string;
  eventTime: string;
  metadata: Record<string, unknown>;
  source: {
    type: 'authenticated' | 'public';
    accountId: string;
    authType?: 'api_key' | 'jwt';
    clientId?: string;
  };
}

// Mapped domain batch event (camelCase)
export interface TriggerBatchEvent {
  id: string;
  triggerId: string;
  eventCount: number;
  eventTime: string;
  source: {
    type: 'authenticated' | 'public';
    accountId?: string; // Optional for public events
    authType?: 'api_key' | 'jwt';
    clientId?: string;
  };
}
