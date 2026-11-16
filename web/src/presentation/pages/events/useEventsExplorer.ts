import { keepPreviousData, useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { useCallback, useMemo } from 'react';
import { MetadataFilters, TriggerEvent } from '@/domain/entities/Event';
import { EventsScope } from '@/domain/repositories/EventRepository';
import { eventRepository } from '@/infrastructure/repositories';
import { TimeRange, TIME_RANGE_TO_FROM } from '@/shared/constants/config';
import { getScopedEventsUseCase, getScopedMetadataSchemaUseCase } from '@/shared/useCases/events';
import { METADATA_SCHEMA_QUERY_KEY } from '../../hooks/useMetadataSchema';
import { MergedMetadataSchema } from './eventsExplorerModel';

export const EVENTS_EXPLORER_QUERY_KEY = ['eventsExplorer'] as const;

const DEFAULT_LIMIT = 100;
const NO_SCHEMA: MergedMetadataSchema = { fields: {}, totalEventsAnalyzed: 0 };

export interface UseEventsExplorerParams {
  timeRange: Exclude<TimeRange, 'custom'>;
  filter?: MetadataFilters;
  /** Events per page (server max 200). */
  limit?: number;
}

export interface UseEventsExplorerResult {
  events: TriggerEvent[];
  schema: MergedMetadataSchema;
  /** Opaque cursor of the next page; `null` on the last one. */
  nextCursor: string | null;
  isLoadingEvents: boolean;
  isFetchingNextPage: boolean;
  isPlaceholderData: boolean;
  hasMore: boolean;
  loadMore: () => void;
  eventsError: Error | null;
  refetchEvents: () => void;
  /** Requested triggers the server left out (missing or not readable). */
  skippedTriggerIds: string[];
  /** The scope exceeds the server trigger cap: only the oldest triggers are read. */
  truncated: boolean;
  isLoadingSchema: boolean;
}

/**
 * Events explorer of one scope (workspace, overview, group or trigger selection).
 *
 * Two requests whatever the number of triggers: the events (one global
 * descending cursor, merged server-side) and the schema. Facets are fetched per
 * expanded field by `useFieldFacets`. `scope === null` disables the queries.
 */
export function useEventsExplorer(
  scope: EventsScope | null,
  { timeRange, filter, limit = DEFAULT_LIMIT }: UseEventsExplorerParams,
): UseEventsExplorerResult {
  const getEvents = getScopedEventsUseCase(eventRepository);
  const getSchema = getScopedMetadataSchemaUseCase(eventRepository);

  const from = TIME_RANGE_TO_FROM[timeRange];

  const filterJson = useMemo(() => {
    if (!filter) return undefined;
    const entries = Object.entries(filter).filter(
      ([, value]) => value !== undefined && value !== null && value !== '',
    );
    if (entries.length === 0) return undefined;
    return JSON.stringify(Object.fromEntries(entries));
  }, [filter]);

  const eventsQuery = useInfiniteQuery({
    queryKey: [...EVENTS_EXPLORER_QUERY_KEY, scope, from, filterJson, limit],
    queryFn: ({ pageParam }) =>
      getEvents(scope as EventsScope, {
        from,
        filter: filterJson,
        sort: 'desc',
        limit,
        cursor: pageParam ?? undefined,
      }),
    initialPageParam: null as string | null,
    // The cursor goes back to the server verbatim.
    getNextPageParam: (lastPage) =>
      lastPage.hasMore ? (lastPage.nextCursor ?? undefined) : undefined,
    enabled: scope !== null,
    placeholderData: keepPreviousData,
  });

  const schemaQuery = useQuery({
    queryKey: [...METADATA_SCHEMA_QUERY_KEY, 'scoped', scope],
    queryFn: () => getSchema(scope as EventsScope),
    enabled: scope !== null,
    staleTime: 5 * 60 * 1000,
  });

  // The server already returns the pages in one global descending order.
  const events = useMemo(
    () => eventsQuery.data?.pages.flatMap((page) => page.events) ?? [],
    [eventsQuery.data],
  );

  const schema = useMemo<MergedMetadataSchema>(
    () =>
      schemaQuery.data
        ? {
            fields: schemaQuery.data.fields,
            totalEventsAnalyzed: schemaQuery.data.totalEventsAnalyzed,
          }
        : NO_SCHEMA,
    [schemaQuery.data],
  );

  const isPlaceholderData = eventsQuery.isPlaceholderData;
  const pages = isPlaceholderData ? [] : (eventsQuery.data?.pages ?? []);
  const skippedTriggerIds = [
    ...new Set([
      ...pages.flatMap((page) => page.skippedTriggerIds),
      ...(schemaQuery.data?.skippedTriggerIds ?? []),
    ]),
  ];
  const truncated = pages.some((page) => page.truncated) || (schemaQuery.data?.truncated ?? false);
  const nextCursor = pages.length > 0 ? (pages[pages.length - 1].nextCursor ?? null) : null;
  // While placeholder data is shown, `hasNextPage` still reflects the previous
  // query; using it would fire "Load more" with a stale cursor and skip page 1.
  const hasMore = (eventsQuery.hasNextPage ?? false) && !isPlaceholderData;

  const refetchEvents = useCallback(() => {
    void eventsQuery.refetch();
  }, [eventsQuery]);

  const loadMore = useCallback(() => {
    if (eventsQuery.isPlaceholderData) return;
    void eventsQuery.fetchNextPage();
  }, [eventsQuery]);

  return {
    events,
    schema,
    nextCursor,
    isLoadingEvents: eventsQuery.isLoading,
    isFetchingNextPage: eventsQuery.isFetchingNextPage,
    isPlaceholderData,
    hasMore,
    loadMore,
    eventsError: eventsQuery.error,
    refetchEvents,
    skippedTriggerIds,
    truncated,
    isLoadingSchema: schemaQuery.isLoading,
  };
}
