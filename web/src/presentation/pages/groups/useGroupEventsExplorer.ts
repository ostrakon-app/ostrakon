import { keepPreviousData, useInfiniteQuery, useQueries } from '@tanstack/react-query';
import { useMemo } from 'react';
import {
  MetadataFilters,
  MetadataSchemaResponse,
  TriggerEvent,
} from '@/domain/entities/Event';
import { Trigger } from '@/domain/entities/Trigger';
import { eventRepository } from '@/infrastructure/repositories';
import { useGroupTriggers } from '@/presentation/hooks/useGroups';
import { METADATA_SCHEMA_QUERY_KEY } from '@/presentation/hooks/useMetadataSchema';
import {
  mergeMetadataSchemas,
  sortEventsByTimeDesc,
} from '@/presentation/pages/events/eventsExplorerModel';
import { getMetadataSchemaUseCase, getTriggerEventsUseCase } from '@/shared/useCases/events';

// The REST API is trigger-scoped, so a group explorer fans out one query per
// group trigger and merges the pages, like the global events explorer. Each
// trigger keeps its own cursor; "Load more" advances every trigger that has more.
const GROUP_EVENTS_FROM = 'now-24h';
const DEFAULT_LIMIT_PER_TRIGGER = 50;

const NO_TRIGGERS: Trigger[] = [];

interface GroupEventsPage {
  events: TriggerEvent[];
  /** Per-trigger cursor; `null` means the trigger is exhausted. */
  cursors: Record<string, string | null>;
  hasMore: boolean;
  failedTriggerIds: string[];
}

export interface UseGroupEventsExplorerParams {
  filter?: MetadataFilters;
  limitPerTrigger?: number;
}

export interface UseGroupEventsExplorerResult {
  triggers: Trigger[];
  events: TriggerEvent[];
  schema: MetadataSchemaResponse;
  isLoading: boolean;
  isFetchingNextPage: boolean;
  isPlaceholderData: boolean;
  hasMore: boolean;
  loadMore: () => void;
  /** Triggers whose events query failed; the rest of the group still renders. */
  failedTriggerIds: string[];
  refetch: () => void;
}

export function useGroupEventsExplorer(
  groupId: string,
  { filter, limitPerTrigger = DEFAULT_LIMIT_PER_TRIGGER }: UseGroupEventsExplorerParams = {},
): UseGroupEventsExplorerResult {
  const getEvents = getTriggerEventsUseCase(eventRepository);
  const getSchema = getMetadataSchemaUseCase(eventRepository);

  const { data: groupTriggers, isLoading: isLoadingTriggers } = useGroupTriggers(groupId);
  const triggers = useMemo(
    () => (groupTriggers ?? NO_TRIGGERS).filter((trigger) => trigger.groupId === groupId),
    [groupTriggers, groupId],
  );

  const filterEntries = filter
    ? Object.entries(filter).filter(
        ([, value]) => value !== undefined && value !== null && value !== '',
      )
    : [];
  const filterJson =
    filterEntries.length > 0 ? JSON.stringify(Object.fromEntries(filterEntries)) : undefined;

  const triggerIdsKey = triggers.map((trigger) => trigger.id).join(',');

  // The query key carries the range and filter, so changing either starts a
  // fresh query and the per-trigger cursors reset with it.
  const eventsQuery = useInfiniteQuery({
    queryKey: ['group', groupId, 'events', triggerIdsKey, GROUP_EVENTS_FROM, filterJson, limitPerTrigger],
    queryFn: async ({ pageParam }): Promise<GroupEventsPage> => {
      const cursors = pageParam;
      const targets = cursors
        ? triggers.filter((trigger) => cursors[trigger.id] !== null)
        : triggers;

      const settled = await Promise.allSettled(
        targets.map(async (trigger) => ({
          triggerId: trigger.id,
          response: await getEvents(trigger.id, {
            from: GROUP_EVENTS_FROM,
            filter: filterJson,
            sort: 'desc',
            limit: limitPerTrigger,
            cursor: cursors?.[trigger.id] ?? undefined,
          }),
        })),
      );

      // A failing trigger is marked exhausted so the rest of the group still pages.
      const nextCursors: Record<string, string | null> = {};
      for (const trigger of triggers) nextCursors[trigger.id] = null;

      const pageEvents: TriggerEvent[] = [];
      const failed: string[] = [];
      let hasMore = false;
      settled.forEach((result, index) => {
        if (result.status === 'rejected') {
          failed.push(targets[index].id);
          return;
        }
        const { triggerId, response } = result.value;
        pageEvents.push(...response.events);
        if (response.hasMore && response.nextCursor) {
          nextCursors[triggerId] = response.nextCursor;
          hasMore = true;
        }
      });

      return { events: pageEvents, cursors: nextCursors, hasMore, failedTriggerIds: failed };
    },
    initialPageParam: null as Record<string, string | null> | null,
    getNextPageParam: (lastPage) => (lastPage.hasMore ? lastPage.cursors : undefined),
    enabled: !!groupId && triggers.length > 0,
    placeholderData: keepPreviousData,
  });

  const schemaQueries = useQueries({
    queries: triggers.map((trigger) => ({
      queryKey: [...METADATA_SCHEMA_QUERY_KEY, trigger.id],
      queryFn: () => getSchema(trigger.id),
      staleTime: 5 * 60 * 1000,
    })),
  });

  const events = useMemo(
    () => sortEventsByTimeDesc(eventsQuery.data?.pages.flatMap((page) => page.events) ?? []),
    [eventsQuery.data],
  );

  const schema = useMemo<MetadataSchemaResponse>(() => {
    const merged = mergeMetadataSchemas(schemaQueries.map((query) => query.data));
    return {
      triggerId: groupId,
      fields: merged.fields,
      totalEventsAnalyzed: merged.totalEventsAnalyzed,
    };
  }, [schemaQueries, groupId]);

  // While placeholder data is shown, `hasNextPage` still reflects the previous
  // query; using it would fire "Load more" with a stale cursor map.
  const isPlaceholderData = eventsQuery.isPlaceholderData;
  const failedTriggerIds = isPlaceholderData
    ? []
    : [...new Set(eventsQuery.data?.pages.flatMap((page) => page.failedTriggerIds) ?? [])];

  return {
    triggers,
    events,
    schema,
    isLoading: isLoadingTriggers || eventsQuery.isLoading,
    isFetchingNextPage: eventsQuery.isFetchingNextPage,
    isPlaceholderData,
    hasMore: (eventsQuery.hasNextPage ?? false) && !isPlaceholderData,
    loadMore: () => {
      if (eventsQuery.isPlaceholderData) return;
      void eventsQuery.fetchNextPage();
    },
    failedTriggerIds,
    refetch: () => {
      void eventsQuery.refetch();
    },
  };
}
