import { keepPreviousData, useInfiniteQuery, useQueries } from '@tanstack/react-query';
import { useCallback, useMemo } from 'react';
import { MetadataFilters, TriggerEvent, TriggerEventsResponse } from '@/domain/entities/Event';
import { TriggerWithStats } from '@/domain/entities/Trigger';
import { eventRepository } from '@/infrastructure/repositories';
import { TimeRange, TIME_RANGE_TO_FROM } from '@/shared/constants/config';
import { CustomDateRange, formatDateForApi } from '@/shared/types/dateRange';
import {
  getMetadataSchemaUseCase,
  getStatsUseCase,
  getTriggerEventsUseCase,
} from '@/shared/useCases/events';
import { METADATA_SCHEMA_QUERY_KEY } from '../../hooks/useMetadataSchema';
import { useTriggers } from '../../hooks/useTriggers';
import {
  MergedMetadataSchema,
  MergedStats,
  mergeMetadataSchemas,
  mergeStats,
  minIntervalForRange,
  resolveInterval,
  sortEventsByTimeDesc,
} from './eventsExplorerModel';

export const EVENTS_EXPLORER_QUERY_KEY = ['eventsExplorer'] as const;
export const EVENTS_EXPLORER_STATS_QUERY_KEY = ['eventsExplorerStats'] as const;

const DEFAULT_LIMIT_PER_TRIGGER = 50;
const NO_TRIGGERS: TriggerWithStats[] = [];

interface EventsExplorerPage {
  events: TriggerEvent[];
  /** Per-trigger cursor; `null` means the trigger is exhausted. */
  cursors: Record<string, string | null>;
  hasMore: boolean;
  failedTriggerIds: string[];
}

export interface UseEventsExplorerParams {
  timeRange: TimeRange;
  customRange?: CustomDateRange | null;
  interval: string;
  triggerId?: string | null;
  filter?: MetadataFilters;
  limitPerTrigger?: number;
}

export interface UseEventsExplorerResult {
  triggers: TriggerWithStats[];
  scopedTriggers: TriggerWithStats[];
  isLoadingTriggers: boolean;
  triggersError: Error | null;
  refetchTriggers: () => void;
  events: TriggerEvent[];
  schema: MergedMetadataSchema;
  stats: MergedStats;
  nextCursor: string | null;
  isLoadingEvents: boolean;
  isFetchingNextPage: boolean;
  isPlaceholderData: boolean;
  hasMore: boolean;
  loadMore: () => void;
  eventsError: Error | null;
  refetchEvents: () => void;
  failedTriggerIds: string[];
  isLoadingSchema: boolean;
  isLoadingStats: boolean;
}

/**
 * Global events explorer.
 *
 * The REST API is trigger-scoped, so "global" means fanning out one paginated
 * query per accessible trigger and merging the pages client-side. Each trigger
 * keeps its own cursor; "Load more" advances every trigger that still has
 * results.
 */
export function useEventsExplorer({
  timeRange,
  customRange,
  interval,
  triggerId,
  filter,
  limitPerTrigger = DEFAULT_LIMIT_PER_TRIGGER,
}: UseEventsExplorerParams): UseEventsExplorerResult {
  const getEvents = getTriggerEventsUseCase(eventRepository);
  const getSchema = getMetadataSchemaUseCase(eventRepository);
  const getStats = getStatsUseCase(eventRepository);

  const triggersQuery = useTriggers();
  const triggers = triggersQuery.data ?? NO_TRIGGERS;

  const scopedTriggers = useMemo(
    () => (triggerId ? triggers.filter((trigger) => trigger.id === triggerId) : triggers),
    [triggers, triggerId],
  );
  const triggerIdsKey = scopedTriggers.map((trigger) => trigger.id).join(',');

  const timeParams = useMemo(() => {
    if (timeRange === 'custom') {
      if (!customRange) return null;
      return {
        from: formatDateForApi(customRange.from),
        to: formatDateForApi(customRange.to),
      };
    }
    return { from: TIME_RANGE_TO_FROM[timeRange] };
  }, [timeRange, customRange]);

  const filterJson = useMemo(() => {
    if (!filter) return undefined;
    const entries = Object.entries(filter).filter(
      ([, value]) => value !== undefined && value !== null && value !== '',
    );
    if (entries.length === 0) return undefined;
    return JSON.stringify(Object.fromEntries(entries));
  }, [filter]);

  // A small interval over a long range explodes the bucket count (1m × 1y is
  // ~525k buckets per trigger), so clamp it to the range minimum.
  const minInterval = useMemo(
    () => minIntervalForRange(timeRange, customRange),
    [timeRange, customRange],
  );
  const effectiveInterval = resolveInterval(interval, minInterval);

  const eventsQuery = useInfiniteQuery({
    queryKey: [
      EVENTS_EXPLORER_QUERY_KEY,
      triggerIdsKey,
      timeParams?.from,
      timeParams?.to,
      filterJson,
      limitPerTrigger,
    ],
    queryFn: async ({ pageParam }): Promise<EventsExplorerPage> => {
      if (!timeParams) throw new Error('time range is required');
      const cursors = pageParam;
      const targets = cursors
        ? scopedTriggers.filter((trigger) => cursors[trigger.id] !== null)
        : scopedTriggers;

      const settled = await Promise.allSettled(
        targets.map(async (trigger) => {
          const response = await getEvents(trigger.id, {
            ...timeParams,
            filter: filterJson,
            sort: 'desc',
            limit: limitPerTrigger,
            cursor: cursors?.[trigger.id] ?? undefined,
          });
          return { triggerId: trigger.id, response };
        }),
      );

      const pages: Array<{ triggerId: string; response: TriggerEventsResponse }> = [];
      const failedTriggerIds: string[] = [];
      settled.forEach((result, index) => {
        if (result.status === 'fulfilled') {
          pages.push(result.value);
        } else {
          // A 403/404 on one trigger must not blank the whole explorer. Mark it
          // exhausted (its cursor stays `null`) and surface a partial-error banner.
          failedTriggerIds.push(targets[index].id);
        }
      });

      const nextCursors: Record<string, string | null> = {};
      for (const trigger of scopedTriggers) {
        nextCursors[trigger.id] = null;
      }

      let hasMore = false;
      for (const { triggerId: id, response } of pages) {
        if (response.hasMore && response.nextCursor) {
          nextCursors[id] = response.nextCursor;
          hasMore = true;
        }
      }

      return {
        events: pages.flatMap((page) => page.response.events),
        cursors: nextCursors,
        hasMore,
        failedTriggerIds,
      };
    },
    initialPageParam: null as Record<string, string | null> | null,
    getNextPageParam: (lastPage) => (lastPage.hasMore ? lastPage.cursors : undefined),
    enabled: scopedTriggers.length > 0 && timeParams !== null,
    placeholderData: keepPreviousData,
  });

  const schemaQueries = useQueries({
    queries: scopedTriggers.map((trigger) => ({
      queryKey: [...METADATA_SCHEMA_QUERY_KEY, trigger.id],
      queryFn: () => getSchema(trigger.id),
      staleTime: 5 * 60 * 1000,
    })),
  });

  const statsQueries = useQueries({
    queries: scopedTriggers.map((trigger) => ({
      queryKey: [
        ...EVENTS_EXPLORER_STATS_QUERY_KEY,
        trigger.id,
        timeParams?.from,
        timeParams?.to,
        effectiveInterval,
        filterJson,
      ],
      queryFn: () => {
        if (!timeParams) throw new Error('time range is required');
        return getStats(trigger.id, {
          ...timeParams,
          interval: effectiveInterval,
          filter: filterJson,
        });
      },
      enabled: timeParams !== null,
    })),
  });

  const events = useMemo(
    () => sortEventsByTimeDesc(eventsQuery.data?.pages.flatMap((page) => page.events) ?? []),
    [eventsQuery.data],
  );

  const schema = mergeMetadataSchemas(schemaQueries.map((query) => query.data));
  const stats = mergeStats(statsQueries.map((query) => query.data));

  const isPlaceholderData = eventsQuery.isPlaceholderData;
  const lastPage = eventsQuery.data?.pages[eventsQuery.data.pages.length - 1];
  const failedTriggerIds = isPlaceholderData
    ? []
    : [...new Set(eventsQuery.data?.pages.flatMap((page) => page.failedTriggerIds) ?? [])];
  const nextCursor =
    isPlaceholderData || !lastPage
      ? null
      : (Object.values(lastPage.cursors).find((cursor): cursor is string => cursor !== null) ??
        null);
  // While placeholder data is shown, `hasNextPage` still reflects the previous
  // query; using it would fire "Load more" with a stale cursor map and skip page 1.
  const hasMore = (eventsQuery.hasNextPage ?? false) && !isPlaceholderData;

  const refetchTriggers = useCallback(() => {
    void triggersQuery.refetch();
  }, [triggersQuery]);

  const refetchEvents = useCallback(() => {
    void eventsQuery.refetch();
  }, [eventsQuery]);

  const loadMore = useCallback(() => {
    if (eventsQuery.isPlaceholderData) return;
    void eventsQuery.fetchNextPage();
  }, [eventsQuery]);

  return {
    triggers,
    scopedTriggers,
    isLoadingTriggers: triggersQuery.isLoading,
    triggersError: triggersQuery.error,
    refetchTriggers,
    events,
    schema,
    stats,
    nextCursor,
    isLoadingEvents: eventsQuery.isLoading,
    isFetchingNextPage: eventsQuery.isFetchingNextPage,
    isPlaceholderData,
    hasMore,
    loadMore,
    eventsError: eventsQuery.error,
    refetchEvents,
    failedTriggerIds,
    isLoadingSchema: schemaQueries.some((query) => query.isLoading),
    isLoadingStats: statsQueries.some((query) => query.isLoading),
  };
}
