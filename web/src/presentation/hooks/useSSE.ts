import { useQueryClient, InfiniteData } from '@tanstack/react-query';
import { useEffect, useRef, useState, useCallback, useId } from 'react';
import { TriggerEventsResponse } from '../../domain/entities/Event';
import { Group } from '../../domain/entities/Group';
import {
  SSEConnectionState,
  SSEEventData,
  SSEBatchEventData,
  SSEHeartbeatData,
  SSEConnectedData,
  TriggerBatchEvent,
  TriggerEvent,
} from '../../domain/entities/SSEEvent';
import { StatsResponse } from '../../domain/entities/Stats';
import { TriggerWithStats, PublicTriggerWithStats, PublicTrigger } from '../../domain/entities/Trigger';
import { SSEClient, createSSEClient, mapEventToDomain, mapBatchEventToDomain } from '../../infrastructure/api/sseClient';
import { ownerFilterFromWorkspace } from '../../shared/useCases/workspace';
import { useAuthStore } from '../stores/authStore';
import { useSSEStatusStore } from '../stores/sseStatusStore';
import { useWorkspaceStore } from '../stores/workspaceStore';
import { useDebouncedInvalidation } from './useDebouncedInvalidation';
import { GROUPS_QUERY_KEY } from './useGroups';
import { PUBLIC_TRIGGERS_QUERY_KEY, PUBLIC_TRIGGER_EVENTS_QUERY_KEY } from './usePublicTriggers';
import { TRIGGERS_QUERY_KEY } from './useTriggers';

const debug = (...args: unknown[]) => { if (import.meta.env.DEV) console.log(...args); };

// Define the type locally if not available elsewhere
interface PublicTriggersWithPagination {
  triggers: PublicTriggerWithStats[];
  nextCursor?: string;
}

interface UseSSEOptions {
  enabled?: boolean;
  onEvent?: (event: TriggerEvent) => void;
  /** Aggregated notifications: the ingest worker emits one `batch_event` per trigger per flush. */
  onBatchEvent?: (event: TriggerBatchEvent) => void;
  onConnectionChange?: (state: SSEConnectionState) => void;
}

interface UseSSEResult {
  connectionState: SSEConnectionState;
  lastEvent: TriggerEvent | null;
  lastHeartbeat: Date | null;
  clientId: string | null;
  reconnect: () => void;
  disconnect: () => void;
}

/** Callbacks provided by useSSEBase to the factory, so the specific hook can combine them. */
interface BaseHandlers {
  onHeartbeat: (data: SSEHeartbeatData) => void;
  onConnected: (data: SSEConnectedData) => void;
  onStateChange: (state: SSEConnectionState) => void;
  setLastEvent: (event: TriggerEvent | null) => void;
}

/**
 * Shared base hook that manages SSE connection lifecycle.
 *
 * @param createClient - Factory that receives base handlers and returns a wired SSEClient (or null to skip connecting).
 * @param deps - Dependency array controlling when to reconnect.
 * @param onConnectionChange - Optional callback forwarded from UseSSEOptions.
 * @param listenTokenRefresh - Whether to listen for auth:token-refreshed events (authenticated hooks).
 */
function useSSEBase(
  createClient: (baseHandlers: BaseHandlers) => SSEClient | null,
  deps: unknown[],
  onConnectionChange?: (state: SSEConnectionState) => void,
  listenTokenRefresh = false,
): UseSSEResult {
  const clientRef = useRef<SSEClient | null>(null);
  const streamId = useId();
  const [connectionState, setConnectionState] = useState<SSEConnectionState>(
    SSEConnectionState.DISCONNECTED
  );
  const [lastEvent, setLastEvent] = useState<TriggerEvent | null>(null);
  const [lastHeartbeat, setLastHeartbeat] = useState<Date | null>(null);
  const [clientId, setClientId] = useState<string | null>(null);

  const handleHeartbeat = useCallback((data: SSEHeartbeatData) => {
    setLastHeartbeat(new Date(data.timestamp));
  }, []);

  const handleConnected = useCallback((data: SSEConnectedData) => {
    setClientId(data.client_id);
  }, []);

  const handleStateChange = useCallback(
    (state: SSEConnectionState) => {
      setConnectionState(state);
      useSSEStatusStore.getState().setStreamState(streamId, state);
      onConnectionChange?.(state);
    },
    [onConnectionChange, streamId]
  );

  const reconnect = useCallback(() => {
    clientRef.current?.reconnect();
  }, []);

  const disconnect = useCallback(() => {
    clientRef.current?.disconnect();
  }, []);

  useEffect(() => {
    const client = createClient({
      onHeartbeat: handleHeartbeat,
      onConnected: handleConnected,
      onStateChange: handleStateChange,
      setLastEvent,
    });

    if (!client) {
      if (clientRef.current) {
        clientRef.current.disconnect();
        clientRef.current = null;
      }
      return;
    }

    useSSEStatusStore.getState().registerStream(streamId);
    clientRef.current = client;
    client.connect();

    let handleTokenRefresh: (() => void) | null = null;
    if (listenTokenRefresh) {
      handleTokenRefresh = () => {
        debug('[SSE] Token refreshed, reconnecting');
        clientRef.current?.reconnect();
      };
      window.addEventListener('auth:token-refreshed', handleTokenRefresh);
    }

    return () => {
      if (handleTokenRefresh) {
        window.removeEventListener('auth:token-refreshed', handleTokenRefresh);
      }
      clientRef.current?.disconnect();
      clientRef.current = null;
      useSSEStatusStore.getState().unregisterStream(streamId);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps);

  return {
    connectionState,
    lastEvent,
    lastHeartbeat,
    clientId,
    reconnect,
    disconnect,
  };
}

// ---------------------------------------------------------------------------
// Specific hooks — each only provides its own event/batch handlers and factory
// ---------------------------------------------------------------------------

/**
 * Hook for streaming all events (authenticated)
 * Updates React Query cache for all triggers in real-time
 */
export function useSSEAllEvents(options: UseSSEOptions = {}): UseSSEResult {
  const { enabled = true, onEvent, onBatchEvent, onConnectionChange } = options;
  const queryClient = useQueryClient();
  const isAuthenticated = useAuthStore((s) => !!s.accessToken && !!(s.tokenExpiry && Date.now() < s.tokenExpiry - 60000));
  const activeWorkspaceId = useWorkspaceStore((s) => s.activeWorkspaceId);
  const owner = ownerFilterFromWorkspace(activeWorkspaceId);

  const handleEvent = useCallback(
    (data: SSEEventData, base: BaseHandlers) => {
      const event = mapEventToDomain(data);
      base.setLastEvent(event);
      useSSEStatusStore.getState().recordEvent();

      debug('[SSE] Event data received:', data);

      const currentAccountId = useAuthStore.getState().account?.id;
      const isOurJwtEvent = currentAccountId
        && event.source.accountId === currentAccountId
        && event.source.authType === 'jwt';

      debug('[SSE] Event received:', {
        triggerId: event.triggerId,
        eventAccountId: event.source.accountId,
        authType: event.source.authType,
        currentAccountId,
        isOurJwtEvent,
      });

      if (isOurJwtEvent) {
        debug('[SSE] Ignoring our own JWT event');
        onEvent?.(event);
        return;
      }

      debug('[SSE] Applying external event increment');
      queryClient.setQueriesData<TriggerWithStats[]>(
        { queryKey: TRIGGERS_QUERY_KEY },
        (oldData) =>
          oldData?.map((trigger) =>
            trigger.id === event.triggerId
              ? { ...trigger, count: trigger.count + 1, totalEvents: trigger.totalEvents + 1 }
              : trigger
          )
      );
      queryClient.setQueriesData<TriggerWithStats>(
        { queryKey: ['trigger', event.triggerId] },
        (old) => (old ? { ...old, count: old.count + 1, totalEvents: old.totalEvents + 1 } : old)
      );

      const triggers = queryClient.getQueryData<TriggerWithStats[]>(TRIGGERS_QUERY_KEY);
      const triggerGroupId = triggers?.find((t) => t.id === event.triggerId)?.groupId;
      if (triggerGroupId) {
        queryClient.setQueriesData<Group[]>(
          { queryKey: GROUPS_QUERY_KEY },
          (oldGroups) =>
            oldGroups?.map((g) =>
              g.id === triggerGroupId
                ? { ...g, totalEvents: g.totalEvents + 1 }
                : g
            )
        );
      }

      onEvent?.(event);
    },
    [queryClient, onEvent]
  );

  const handleBatchEvent = useCallback(
    (data: SSEBatchEventData) => {
      const batchEvent = mapBatchEventToDomain(data);
      useSSEStatusStore.getState().recordEvent(batchEvent.eventCount);

      debug('[SSE] Batch event data received:', data);

      const currentAccountId = useAuthStore.getState().account?.id;
      const isOurJwtEvent = currentAccountId
        && batchEvent.source.accountId === currentAccountId
        && batchEvent.source.authType === 'jwt';

      debug('[SSE] Batch event received:', {
        triggerId: batchEvent.triggerId,
        eventCount: batchEvent.eventCount,
        sourceType: batchEvent.source.type,
        authType: batchEvent.source.authType,
        eventAccountId: batchEvent.source.accountId,
        currentAccountId,
        isOurJwtEvent,
      });

      if (isOurJwtEvent) {
        debug('[SSE] Ignoring our own JWT batch event');
        onBatchEvent?.(batchEvent);
        return;
      }

      debug('[SSE] Applying external batch event increment:', batchEvent.eventCount);
      queryClient.setQueriesData<TriggerWithStats[]>(
        { queryKey: TRIGGERS_QUERY_KEY },
        (oldData) =>
          oldData?.map((trigger) =>
            trigger.id === batchEvent.triggerId
              ? { ...trigger, count: trigger.count + batchEvent.eventCount, totalEvents: trigger.totalEvents + batchEvent.eventCount }
              : trigger
          )
      );
      queryClient.setQueriesData<TriggerWithStats>(
        { queryKey: ['trigger', batchEvent.triggerId] },
        (old) => (old ? { ...old, count: old.count + batchEvent.eventCount, totalEvents: old.totalEvents + batchEvent.eventCount } : old)
      );

      const triggers = queryClient.getQueryData<TriggerWithStats[]>(TRIGGERS_QUERY_KEY);
      const triggerGroupId = triggers?.find((t) => t.id === batchEvent.triggerId)?.groupId;
      if (triggerGroupId) {
        queryClient.setQueriesData<Group[]>(
          { queryKey: GROUPS_QUERY_KEY },
          (oldGroups) =>
            oldGroups?.map((g) =>
              g.id === triggerGroupId
                ? { ...g, totalEvents: g.totalEvents + batchEvent.eventCount }
                : g
            )
        );
      }

      onBatchEvent?.(batchEvent);
    },
    [queryClient, onBatchEvent]
  );

  const createClientFn = useCallback(
    (base: BaseHandlers) => {
      if (!enabled || !isAuthenticated) {
        debug('[SSE] Not connecting - disabled or not authenticated');
        return null;
      }

      debug('[SSE] Connecting to all events stream');
      return createSSEClient.allEvents({
        owner,
        onEvent: (data) => handleEvent(data, base),
        onBatchEvent: handleBatchEvent,
        onHeartbeat: base.onHeartbeat,
        onConnected: base.onConnected,
        onStateChange: base.onStateChange,
      });
    },
    [enabled, isAuthenticated, owner, handleEvent, handleBatchEvent]
  );

  return useSSEBase(
    createClientFn,
    [enabled, isAuthenticated, owner, handleEvent, handleBatchEvent],
    onConnectionChange,
    true, // listenTokenRefresh
  );
}

/**
 * Hook for streaming events for a specific trigger (authenticated)
 */
export function useSSETriggerEvents(
  triggerId: string | undefined,
  options: UseSSEOptions = {}
): UseSSEResult {
  const { enabled = true, onEvent, onConnectionChange } = options;
  const queryClient = useQueryClient();
  const isAuthenticated = useAuthStore((s) => !!s.accessToken && !!(s.tokenExpiry && Date.now() < s.tokenExpiry - 60000));
  const invalidateChartDebounced = useDebouncedInvalidation(2000);

  const handleEvent = useCallback(
    (data: SSEEventData, base: BaseHandlers) => {
      const event = mapEventToDomain(data);
      base.setLastEvent(event);
      useSSEStatusStore.getState().recordEvent();

      debug('[SSE] Event data received:', data);

      const currentAccountId = useAuthStore.getState().account?.id;
      const isOurJwtEvent = currentAccountId
        && event.source.accountId === currentAccountId
        && event.source.authType === 'jwt';

      debug('[SSE:Trigger] Event received:', {
        triggerId: event.triggerId,
        eventAccountId: event.source.accountId,
        authType: event.source.authType,
        currentAccountId,
        isOurJwtEvent,
      });

      if (isOurJwtEvent) {
        debug('[SSE:Trigger] Ignoring our own JWT event');
        onEvent?.(event);
        return;
      }

      debug('[SSE:Trigger] Applying external event increment');
      queryClient.setQueriesData<TriggerWithStats[]>(
        { queryKey: TRIGGERS_QUERY_KEY },
        (oldData) =>
          oldData?.map((trigger) =>
            trigger.id === event.triggerId
              ? { ...trigger, count: trigger.count + 1, totalEvents: trigger.totalEvents + 1 }
              : trigger
          )
      );
      queryClient.setQueriesData<TriggerWithStats>(
        { queryKey: ['trigger', event.triggerId] },
        (old) => (old ? { ...old, count: old.count + 1, totalEvents: old.totalEvents + 1 } : old)
      );
      invalidateChartDebounced(['trigger', event.triggerId]);

      onEvent?.(event);
    },
    [queryClient, onEvent, invalidateChartDebounced]
  );

  const handleBatchEvent = useCallback(
    (data: SSEBatchEventData) => {
      const batchEvent = mapBatchEventToDomain(data);
      useSSEStatusStore.getState().recordEvent(batchEvent.eventCount);

      debug('[SSE] Batch event data received:', data);

      const currentAccountId = useAuthStore.getState().account?.id;
      const isOurJwtEvent = currentAccountId
        && batchEvent.source.accountId === currentAccountId
        && batchEvent.source.authType === 'jwt';

      debug('[SSE:Trigger] Batch event received:', {
        triggerId: batchEvent.triggerId,
        eventCount: batchEvent.eventCount,
        sourceType: batchEvent.source.type,
        authType: batchEvent.source.authType,
        eventAccountId: batchEvent.source.accountId,
        currentAccountId,
        isOurJwtEvent,
      });

      if (isOurJwtEvent) {
        debug('[SSE:Trigger] Ignoring our own JWT batch event');
        return;
      }

      debug('[SSE:Trigger] Applying external batch event increment:', batchEvent.eventCount);
      queryClient.setQueriesData<TriggerWithStats[]>(
        { queryKey: TRIGGERS_QUERY_KEY },
        (oldData) =>
          oldData?.map((trigger) =>
            trigger.id === batchEvent.triggerId
              ? { ...trigger, count: trigger.count + batchEvent.eventCount, totalEvents: trigger.totalEvents + batchEvent.eventCount }
              : trigger
          )
      );
      queryClient.setQueriesData<TriggerWithStats>(
        { queryKey: ['trigger', batchEvent.triggerId] },
        (old) => (old ? { ...old, count: old.count + batchEvent.eventCount, totalEvents: old.totalEvents + batchEvent.eventCount } : old)
      );
      invalidateChartDebounced(['trigger', batchEvent.triggerId]);
    },
    [queryClient, invalidateChartDebounced]
  );

  const createClientFn = useCallback(
    (base: BaseHandlers) => {
      if (!enabled || !isAuthenticated || !triggerId) {
        return null;
      }

      return createSSEClient.triggerEvents(triggerId, {
        onEvent: (data) => handleEvent(data, base),
        onBatchEvent: handleBatchEvent,
        onHeartbeat: base.onHeartbeat,
        onConnected: base.onConnected,
        onStateChange: base.onStateChange,
      });
    },
    [enabled, isAuthenticated, triggerId, handleEvent, handleBatchEvent]
  );

  return useSSEBase(
    createClientFn,
    [enabled, isAuthenticated, triggerId, handleEvent, handleBatchEvent],
    onConnectionChange,
    true,
  );
}

/**
 * Hook for streaming public events for a specific trigger (no auth)
 */
export function useSSEPublicTriggerEvents(
  triggerId: string | undefined,
  options: UseSSEOptions = {}
): UseSSEResult {
  const { enabled = true, onEvent, onConnectionChange } = options;
  const queryClient = useQueryClient();
  const invalidateRecentDebounced = useDebouncedInvalidation(2000);

  const handleEvent = useCallback(
    (data: SSEEventData, base: BaseHandlers) => {
      const event = mapEventToDomain(data);
      base.setLastEvent(event);
      useSSEStatusStore.getState().recordEvent();

      // For public triggers, we can't reliably identify our own events
      // since public events may not have consistent account_id
      // Apply all events - the Fire mutation no longer updates stats
      // optimistically, so this stream is the single source of truth.
      queryClient.setQueriesData<StatsResponse>(
        { queryKey: ['publicTriggerStats', event.triggerId] },
        (old) => (old ? { ...old, total: old.total + 1 } : old)
      );

      // Keep the recent-events card live: prepend the streamed event.
      queryClient.setQueriesData<TriggerEventsResponse>(
        { queryKey: [...PUBLIC_TRIGGER_EVENTS_QUERY_KEY, event.triggerId] },
        (old) => {
          if (!old) return old;
          const nextEvent = {
            time: event.eventTime,
            triggerId: event.triggerId,
            metadata: event.metadata,
          };
          return { ...old, events: [nextEvent, ...old.events].slice(0, 50) };
        }
      );

      queryClient.setQueriesData<InfiniteData<PublicTriggersWithPagination>>(
        { queryKey: PUBLIC_TRIGGERS_QUERY_KEY },
        (old) => {
          if (!old) return old;
          return {
            ...old,
            pages: old.pages.map((page) => ({
              ...page,
              triggers: page.triggers.map((t: PublicTriggerWithStats) =>
                t.id === event.triggerId ? { ...t, count: t.count + 1, totalEvents: t.totalEvents + 1 } : t
              ),
            })),
          };
        }
      );

      onEvent?.(event);
    },
    [queryClient, onEvent]
  );

  const handleBatchEvent = useCallback(
    (data: SSEBatchEventData) => {
      const batchEvent = mapBatchEventToDomain(data);
      useSSEStatusStore.getState().recordEvent(batchEvent.eventCount);

      // The public stream sanitizes every source to plain "public", so a batch
      // cannot be attributed to an account. Both our own Fire and anonymous
      // events arrive here: this is the single increment path for the public
      // trigger counter and its in-range stats.
      queryClient.setQueriesData<PublicTrigger>(
        { queryKey: ['publicTrigger', batchEvent.triggerId] },
        (old) => (old ? { ...old, totalEvents: old.totalEvents + batchEvent.eventCount } : old)
      );

      queryClient.setQueriesData<StatsResponse>(
        { queryKey: ['publicTriggerStats', batchEvent.triggerId] },
        (old) => (old ? { ...old, total: old.total + batchEvent.eventCount } : old)
      );

      // Batch events carry no metadata, so refresh the recent-events card
      // instead of prepending a synthetic entry.
      invalidateRecentDebounced([...PUBLIC_TRIGGER_EVENTS_QUERY_KEY, batchEvent.triggerId]);
    },
    [queryClient, invalidateRecentDebounced]
  );

  const createClientFn = useCallback(
    (base: BaseHandlers) => {
      if (!enabled || !triggerId) {
        return null;
      }

      return createSSEClient.publicTriggerEvents(triggerId, {
        onEvent: (data) => handleEvent(data, base),
        onBatchEvent: (data) => handleBatchEvent(data),
        onHeartbeat: base.onHeartbeat,
        onConnected: base.onConnected,
        onStateChange: base.onStateChange,
      });
    },
    [enabled, triggerId, handleEvent, handleBatchEvent]
  );

  return useSSEBase(
    createClientFn,
    [enabled, triggerId, handleEvent, handleBatchEvent],
    onConnectionChange,
    false, // no token refresh for public
  );
}

/**
 * Hook for streaming public events for a specific trigger by slug (no auth)
 */
export function useSSEPublicTriggerBySlug(
  slug: string | undefined,
  options: UseSSEOptions = {}
): UseSSEResult {
  const { enabled = true, onEvent, onConnectionChange } = options;
  const queryClient = useQueryClient();

  const handleEvent = useCallback(
    (data: SSEEventData, base: BaseHandlers) => {
      const event = mapEventToDomain(data);
      base.setLastEvent(event);
      useSSEStatusStore.getState().recordEvent();

      debug('[SSE:Slug] Event received:', {
        triggerId: event.triggerId,
        slug,
        eventTime: event.eventTime,
      });

      // Update stats cache for this trigger
      queryClient.setQueriesData<StatsResponse>(
        { queryKey: ['publicTriggerStats', event.triggerId] },
        (old) => (old ? { ...old, total: old.total + 1 } : old)
      );

      // Also update globalClickerStats by slug
      queryClient.setQueriesData<StatsResponse>(
        { queryKey: ['globalClickerStats', slug] },
        (old) => (old ? { ...old, total: old.total + 1 } : old)
      );

      queryClient.setQueriesData<InfiniteData<PublicTriggersWithPagination>>(
        { queryKey: PUBLIC_TRIGGERS_QUERY_KEY },
        (old) => {
          if (!old) return old;
          return {
            ...old,
            pages: old.pages.map((page) => ({
              ...page,
              triggers: page.triggers.map((t: PublicTriggerWithStats) =>
                t.id === event.triggerId ? { ...t, count: t.count + 1, totalEvents: t.totalEvents + 1 } : t
              ),
            })),
          };
        }
      );

      // Update global clicker trigger cache
      queryClient.setQueriesData<PublicTrigger>(
        { queryKey: ['globalClickerTrigger'] },
        (old) => old?.id === event.triggerId
          ? { ...old, totalEvents: old.totalEvents + 1 }
          : old
      );

      onEvent?.(event);
    },
    [queryClient, slug, onEvent]
  );

  const handleBatchEvent = useCallback(
    (data: SSEBatchEventData, base: BaseHandlers) => {
      const batchEvent = mapBatchEventToDomain(data);
      useSSEStatusStore.getState().recordEvent(batchEvent.eventCount);

      debug('[SSE:Slug] Batch event received:', {
        triggerId: batchEvent.triggerId,
        eventCount: batchEvent.eventCount,
        slug,
      });

      // Update stats cache - increment by event_count
      queryClient.setQueriesData<StatsResponse>(
        { queryKey: ['publicTriggerStats', batchEvent.triggerId] },
        (old) => (old ? { ...old, total: old.total + batchEvent.eventCount } : old)
      );

      // Also update globalClickerStats by slug
      queryClient.setQueriesData<StatsResponse>(
        { queryKey: ['globalClickerStats', slug] },
        (old) => (old ? { ...old, total: old.total + batchEvent.eventCount } : old)
      );

      queryClient.setQueriesData<InfiniteData<PublicTriggersWithPagination>>(
        { queryKey: PUBLIC_TRIGGERS_QUERY_KEY },
        (old) => {
          if (!old) return old;
          return {
            ...old,
            pages: old.pages.map((page) => ({
              ...page,
              triggers: page.triggers.map((t: PublicTriggerWithStats) =>
                t.id === batchEvent.triggerId ? { ...t, count: t.count + batchEvent.eventCount, totalEvents: t.totalEvents + batchEvent.eventCount } : t
              ),
            })),
          };
        }
      );

      // Update global clicker trigger cache
      queryClient.setQueriesData<PublicTrigger>(
        { queryKey: ['globalClickerTrigger'] },
        (old) => old?.id === batchEvent.triggerId
          ? { ...old, totalEvents: old.totalEvents + batchEvent.eventCount }
          : old
      );

      // Expose as lastEvent so consumers (e.g. GlobalClickerDemo feed) can react
      base.setLastEvent({
        triggerId: batchEvent.triggerId,
        eventTime: batchEvent.eventTime,
        metadata: {},
        source: { type: 'public', accountId: '' },
      });
    },
    [queryClient, slug]
  );

  const createClientFn = useCallback(
    (base: BaseHandlers) => {
      if (!enabled || !slug) {
        return null;
      }

      return createSSEClient.publicTriggerEventsBySlug(slug, {
        onEvent: (data) => handleEvent(data, base),
        onBatchEvent: (data) => handleBatchEvent(data, base),
        onHeartbeat: base.onHeartbeat,
        onConnected: base.onConnected,
        onStateChange: base.onStateChange,
      });
    },
    [enabled, slug, handleEvent, handleBatchEvent]
  );

  return useSSEBase(
    createClientFn,
    [enabled, slug, handleEvent, handleBatchEvent],
    onConnectionChange,
    false,
  );
}
