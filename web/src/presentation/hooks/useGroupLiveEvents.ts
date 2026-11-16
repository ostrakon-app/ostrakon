import { QueryClient, useQueryClient } from '@tanstack/react-query';
import { useCallback, useEffect, useRef } from 'react';
import { Group, GroupStatsResponse } from '../../domain/entities/Group';
import { TriggerBatchEvent, TriggerEvent } from '../../domain/entities/SSEEvent';
import { ScopedStats } from '../../domain/entities/Stats';
import { Trigger } from '../../domain/entities/Trigger';
import { INTERVAL_MS, StatsInterval } from '../../shared/constants/config';
import { ownerFilterFromWorkspace } from '../../shared/useCases/workspace';
import { PERSONAL_WORKSPACE_ID } from '../../shared/workspace';
import { useAuthStore } from '../stores/authStore';
import { useSSEAllEvents } from './useSSE';

interface Bucket {
  time: string;
  count: number;
}

/** Add `count` to the bucket holding `eventTime`, creating it when the slot is new. */
function bumpBuckets(buckets: Bucket[], eventTime: string, intervalMs: number, count: number): Bucket[] {
  const at = Date.parse(eventTime);
  if (Number.isNaN(at)) return buckets;
  const slot = Math.floor(at / intervalMs) * intervalMs;
  const index = buckets.findIndex((bucket) => Date.parse(bucket.time) === slot);
  if (index === -1) return [...buckets, { time: new Date(slot).toISOString(), count }];
  return buckets.map((bucket, i) => (i === index ? { ...bucket, count: bucket.count + count } : bucket));
}

function applyToGroupCaches(
  queryClient: QueryClient,
  groupId: string,
  triggerId: string,
  eventTime: string,
  count: number,
) {
  queryClient.setQueryData<Group>(['group', groupId], (old) =>
    old ? { ...old, totalEvents: old.totalEvents + count } : old,
  );

  queryClient.setQueryData<Trigger[]>(['group', groupId, 'triggers'], (old) =>
    old?.map((trigger) =>
      trigger.id === triggerId ? { ...trigger, totalEvents: trigger.totalEvents + count } : trigger,
    ),
  );

  // Per-trigger 24h stats (hourly buckets, one map for the whole group): feeds
  // the table and "events today". A trigger with no entry was skipped by the
  // API: it stays unknown, a live event must not turn it into a 0-based line.
  queryClient.setQueriesData<ScopedStats>(
    { queryKey: ['group', groupId, 'trigger-stats'] },
    (old) =>
      old?.triggers[triggerId]
        ? {
            ...old,
            triggers: {
              ...old.triggers,
              [triggerId]: bumpBuckets(old.triggers[triggerId], eventTime, INTERVAL_MS['1h'], count),
            },
          }
        : old,
  );

  // Combined chart: one cache entry per window. A custom `to` is a closed past
  // window, so live events do not belong in it.
  for (const [key, data] of queryClient.getQueriesData<GroupStatsResponse>({
    queryKey: ['group', groupId, 'stats'],
  })) {
    const params = key[3] as { to?: string; interval?: string } | undefined;
    const intervalMs = INTERVAL_MS[params?.interval as StatsInterval];
    if (!data || params?.to || !intervalMs) continue;
    queryClient.setQueryData<GroupStatsResponse>(key, {
      ...data,
      total: data.total + count,
      buckets: bumpBuckets(data.buckets, eventTime, intervalMs, count),
    });
  }
}

/**
 * Live updates for the group details page: ONE all-events stream (the same one
 * the dashboard uses, same workspace filter and reconnection), narrowed
 * client-side to the group's triggers. `useSSEAllEvents` keeps the shared
 * trigger caches current; this adds the group-scoped caches.
 */
export function useGroupLiveEvents(group: Group | undefined, triggerIds: string[]) {
  const groupId = group?.id;
  const queryClient = useQueryClient();
  const triggerIdsRef = useRef(new Set(triggerIds));
  useEffect(() => {
    triggerIdsRef.current = new Set(triggerIds);
  }, [triggerIds]);

  const apply = useCallback(
    (
      triggerId: string,
      eventTime: string,
      count: number,
      source: { accountId?: string; authType?: string },
    ) => {
      if (!groupId || !triggerIdsRef.current.has(triggerId)) return;
      // Our own Fire is applied optimistically and the group queries are
      // invalidated once it is accepted, so counting it here would double it.
      const accountId = useAuthStore.getState().account?.id;
      if (accountId && source.accountId === accountId && source.authType === 'jwt') return;
      applyToGroupCaches(queryClient, groupId, triggerId, eventTime, count);
    },
    [queryClient, groupId],
  );

  const handleEvent = useCallback(
    (event: TriggerEvent) => apply(event.triggerId, event.eventTime, 1, event.source),
    [apply],
  );
  const handleBatchEvent = useCallback(
    (batch: TriggerBatchEvent) =>
      apply(batch.triggerId, batch.eventTime, batch.eventCount, batch.source),
    [apply],
  );

  // The stream follows the group's workspace, not the active one: an org group
  // opened while another workspace is active would otherwise never get events.
  const owner = group
    ? group.ownerType === 'tenant'
      ? ownerFilterFromWorkspace(group.ownerId)
      : ownerFilterFromWorkspace(PERSONAL_WORKSPACE_ID)
    : undefined;

  return useSSEAllEvents({
    enabled: !!group,
    owner,
    onEvent: handleEvent,
    onBatchEvent: handleBatchEvent,
  });
}
