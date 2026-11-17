import { useQueryClient } from '@tanstack/react-query';
import { useRef, useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { TriggerWithStats, EventMode } from '../../domain/entities/Trigger';
import { eventApi } from '../../infrastructure/api/eventApi';
import { MAX_BATCH_SIZE_MAX } from '../../shared/constants/config';
import { GROUPS_QUERY_KEY } from './useGroups';
import { TRIGGERS_QUERY_KEY, triggerRangeIncludesNow } from './useTriggers';

interface QueuedEvent {
  triggerId: string;
  metadata?: Record<string, unknown>;
  eventMode?: EventMode;
  maxBatchSize?: number | null;
}

interface BatchedTriggerEventResult {
  trigger: (
    triggerId: string,
    metadata?: Record<string, unknown>,
    eventMode?: EventMode,
    maxBatchSize?: number | null
  ) => void;
  pendingCount: number;
  isSending: boolean;
}

/** Split a list into chunks of at most `size` items. */
function splitIntoChunks<T>(items: T[], size: number): T[][] {
  const chunks: T[][] = [];
  for (let i = 0; i < items.length; i += size) {
    chunks.push(items.slice(i, i + size));
  }
  return chunks;
}

/**
 * Hook that batches rapid "Fire Event" clicks into a single API request.
 * Queues events and sends them as a batch after a debounce delay.
 * Each click instantly updates the UI via optimistic updates.
 *
 * The batch is split into several `POST /triggers/:id/events/batch` calls when
 * the queue exceeds the trigger's `max_batch_size`, so every queued event is
 * actually sent instead of being truncated server-side.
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
      // The trigger limit is constant per trigger, but the queue may mix a bare
      // single Fire (no limit) with ×N fires; the smallest limit always wins so
      // no chunk ever exceeds what the server will accept.
      const maxBatchSize = Math.max(
        1,
        Math.min(...events.map((e) => e.maxBatchSize ?? MAX_BATCH_SIZE_MAX))
      );

      const rollback = (count: number) => {
        queryClient.setQueriesData<TriggerWithStats[]>(
          { queryKey: TRIGGERS_QUERY_KEY },
          (oldData) =>
            oldData?.map((t) =>
              t.id === triggerId
                ? { ...t, count: Math.max(0, t.count - count), totalEvents: Math.max(0, t.totalEvents - count) }
                : t
            )
        );
        queryClient.setQueriesData<TriggerWithStats>(
          { queryKey: ['trigger', triggerId], predicate: triggerRangeIncludesNow },
          (old) =>
            old ? { ...old, count: Math.max(0, old.count - count), totalEvents: Math.max(0, old.totalEvents - count) } : old
        );
      };

      setIsSending(true);
      try {
        let accepted = 0;

        if (canBatch) {
          // Send as one or more batches, never exceeding max_batch_size.
          const results = await Promise.allSettled(
            splitIntoChunks(events, maxBatchSize).map((chunk) =>
              eventApi.createBatch(
                triggerId,
                chunk.map((e) => ({ metadata: e.metadata }))
              )
            )
          );
          accepted = results.reduce(
            (sum, result) => sum + (result.status === 'fulfilled' ? result.value.accepted : 0),
            0
          );
        } else {
          // Send events individually (for 'click' mode)
          const results = await Promise.allSettled(
            events.map((e) => eventApi.create(triggerId, e.metadata))
          );
          accepted = results.filter((r) => r.status === 'fulfilled').length;
        }

        const failedCount = batchSize - accepted;

        if (accepted === 0) {
          rollback(batchSize);
          toast.error(t('batch.sendFailed'));
        } else if (failedCount > 0) {
          // Partial failure - rollback unaccepted events
          rollback(failedCount);
          toast.warning(t('batch.partialSuccess', { accepted, total: batchSize }));
        }
        // Full success: optimistic update already applied, SSE will ignore our events
        // Invalidate group caches so group detail pages refetch with updated counts
        queryClient.invalidateQueries({ queryKey: GROUPS_QUERY_KEY });
        queryClient.invalidateQueries({ queryKey: ['group'] });
      } finally {
        // `Promise.allSettled` never rejects, so a catch here could only fire on
        // an unexpected throw after events were already accepted (e.g. from
        // invalidateQueries) and would over-rollback them. Keep the finally for
        // the sending flag and drop the misleading catch.
        setIsSending(false);
      }
    },
    [queryClient, t]
  );

  const trigger = useCallback(
    (
      triggerId: string,
      metadata?: Record<string, unknown>,
      eventMode?: EventMode,
      maxBatchSize?: number | null
    ) => {
      // INSTANT optimistic update - increment counter immediately
      queryClient.setQueriesData<TriggerWithStats[]>(
        { queryKey: TRIGGERS_QUERY_KEY },
        (oldData) =>
          oldData?.map((t) =>
            t.id === triggerId ? { ...t, count: t.count + 1, totalEvents: t.totalEvents + 1 } : t
          )
      );
      queryClient.setQueriesData<TriggerWithStats>(
        { queryKey: ['trigger', triggerId], predicate: triggerRangeIncludesNow },
        (old) => (old ? { ...old, count: old.count + 1, totalEvents: old.totalEvents + 1 } : old)
      );

      // Add event to queue
      const queue = queueRef.current.get(triggerId) || [];
      queue.push({ triggerId, metadata, eventMode, maxBatchSize });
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
