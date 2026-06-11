import { useQueryClient } from '@tanstack/react-query';
import { useRef, useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { TriggerWithStats, EventMode } from '../../domain/entities/Trigger';
import { eventApi } from '../../infrastructure/api/eventApi';
import { TRIGGERS_QUERY_KEY } from './useTriggers';
import { GROUPS_QUERY_KEY } from './useGroups';

interface QueuedEvent {
  triggerId: string;
  metadata?: Record<string, unknown>;
  eventMode?: EventMode;
}

interface BatchedTriggerEventResult {
  trigger: (triggerId: string, metadata?: Record<string, unknown>, eventMode?: EventMode) => void;
  pendingCount: number;
  isSending: boolean;
}

/**
 * Hook that batches rapid "Fire Event" clicks into a single API request.
 * Queues events and sends them as a batch after a debounce delay.
 * Each click instantly updates the UI via optimistic updates.
 *
 * @param delay - Debounce delay in milliseconds (default: 300ms)
 */
export function useBatchedTriggerEvent(delay: number = 300): BatchedTriggerEventResult {
  const queryClient = useQueryClient();
  const { t } = useTranslation('triggers');
  const queueRef = useRef<Map<string, QueuedEvent[]>>(new Map());
  const timeoutRef = useRef<Map<string, ReturnType<typeof setTimeout>>>(new Map());
  const [pendingCount, setPendingCount] = useState(0);
  const [isSending, setIsSending] = useState(false);

  const flushBatch = useCallback(
    async (triggerId: string) => {
      const events = queueRef.current.get(triggerId);
      if (!events || events.length === 0) return;

      // Clear the queue for this trigger
      const batchSize = events.length;
      queueRef.current.delete(triggerId);
      timeoutRef.current.delete(triggerId);

      // Update pending count
      setPendingCount((prev) => Math.max(0, prev - batchSize));

      // Check if batching is allowed based on eventMode
      const eventMode = events[0]?.eventMode;
      const canBatch = eventMode !== 'click';

      try {
        setIsSending(true);

        if (canBatch && batchSize > 1) {
          // Send as batch
          const response = await eventApi.createBatch(
            triggerId,
            events.map((e) => ({ metadata: e.metadata }))
          );

          if (response.accepted < response.total) {
            // Partial failure - rollback unaccepted events
            const rollbackCount = response.total - response.accepted;
            queryClient.setQueriesData<TriggerWithStats[]>(
              { queryKey: TRIGGERS_QUERY_KEY },
              (oldData) =>
                oldData?.map((t) =>
                  t.id === triggerId
                    ? { ...t, count: Math.max(0, t.count - rollbackCount), totalEvents: Math.max(0, t.totalEvents - rollbackCount) }
                    : t
                )
            );
            queryClient.setQueriesData<TriggerWithStats>(
              { queryKey: ['trigger', triggerId] },
              (old) =>
                old ? { ...old, count: Math.max(0, old.count - rollbackCount), totalEvents: Math.max(0, old.totalEvents - rollbackCount) } : old
            );
            toast.warning(t('batch.partialSuccess', { accepted: response.accepted, total: response.total }));
          }
        } else {
          // Send events individually (for 'click' mode or single event)
          const results = await Promise.allSettled(
            events.map((e) => eventApi.create(triggerId, e.metadata))
          );

          const failedCount = results.filter((r) => r.status === 'rejected').length;
          if (failedCount > 0) {
            // Rollback failed events
            queryClient.setQueriesData<TriggerWithStats[]>(
              { queryKey: TRIGGERS_QUERY_KEY },
              (oldData) =>
                oldData?.map((t) =>
                  t.id === triggerId
                    ? { ...t, count: Math.max(0, t.count - failedCount), totalEvents: Math.max(0, t.totalEvents - failedCount) }
                    : t
                )
            );
            queryClient.setQueriesData<TriggerWithStats>(
              { queryKey: ['trigger', triggerId] },
              (old) =>
                old ? { ...old, count: Math.max(0, old.count - failedCount), totalEvents: Math.max(0, old.totalEvents - failedCount) } : old
            );
            toast.warning(t('batch.partialSuccess', { accepted: batchSize - failedCount, total: batchSize }));
          }
        }
        // Success: optimistic update already applied, SSE will ignore our events
      } catch (_error) {
        // Full rollback on error - decrement count by batch size
        queryClient.setQueriesData<TriggerWithStats[]>(
          { queryKey: TRIGGERS_QUERY_KEY },
          (oldData) =>
            oldData?.map((t) =>
              t.id === triggerId
                ? { ...t, count: Math.max(0, t.count - batchSize), totalEvents: Math.max(0, t.totalEvents - batchSize) }
                : t
            )
        );
        queryClient.setQueriesData<TriggerWithStats>(
          { queryKey: ['trigger', triggerId] },
          (old) =>
            old ? { ...old, count: Math.max(0, old.count - batchSize), totalEvents: Math.max(0, old.totalEvents - batchSize) } : old
        );

        toast.error(t('batch.sendFailed'));
      } finally {
        setIsSending(false);
      }
    },
    [queryClient]
  );

  const trigger = useCallback(
    (triggerId: string, metadata?: Record<string, unknown>, eventMode?: EventMode) => {
      // INSTANT optimistic update - increment counter immediately
      const updater = (old: TriggerWithStats) => old ? { ...old, count: old.count + 1, totalEvents: old.totalEvents + 1 } : old;
      queryClient.setQueriesData<TriggerWithStats[]>(
        { queryKey: TRIGGERS_QUERY_KEY },
        (oldData) =>
          oldData?.map((t) =>
            t.id === triggerId ? { ...t, count: t.count + 1, totalEvents: t.totalEvents + 1 } : t
          )
      );
      queryClient.setQueriesData<TriggerWithStats>(
        { queryKey: ['trigger', triggerId] },
        updater
      );
      // Also update group-level caches so group detail + group trigger cards reflect the count
      queryClient.setQueriesData<TriggerWithStats[]>(
        { queryKey: ['group'], exact: false },
        (oldData) =>
          oldData?.map((t) =>
            t.id === triggerId ? { ...t, count: t.count + 1, totalEvents: t.totalEvents + 1 } : t
          )
      );

      // Add event to queue
      const queue = queueRef.current.get(triggerId) || [];
      queue.push({ triggerId, metadata, eventMode });
      queueRef.current.set(triggerId, queue);

      // Update pending count
      setPendingCount((prev) => prev + 1);

      // Clear existing timeout for this trigger
      const existingTimeout = timeoutRef.current.get(triggerId);
      if (existingTimeout) {
        clearTimeout(existingTimeout);
      }

      // Set new timeout to flush batch
      const timeout = setTimeout(() => {
        flushBatch(triggerId);
      }, delay);
      timeoutRef.current.set(triggerId, timeout);
    },
    [delay, flushBatch, queryClient]
  );

  return {
    trigger,
    pendingCount,
    isSending,
  };
}
