import { useInfiniteQuery, useQuery, useMutation, useQueryClient, InfiniteData, keepPreviousData } from '@tanstack/react-query';
import { TriggerEventsParams } from '../../domain/entities/Event';
import { PublicTriggerListParams, CreateEventRequest, PublicTriggerWithStats } from '../../domain/entities/Trigger';
import { StatsParams } from '../../domain/repositories/EventRepository';
import { publicTriggerRepository } from '../../infrastructure/repositories';
import { TimeRange } from '../../shared/constants/config';
import { PublicTriggersWithPagination,
  getPublicTriggersUseCase,
  getPublicTriggerStatsUseCase,
  createPublicEventUseCase } from '../../shared/useCases/publicTriggers';
import { usePublicTriggersEnabled } from './usePublicTriggersEnabled';

export const PUBLIC_TRIGGERS_QUERY_KEY = ['publicTriggers'];
export const PUBLIC_TRIGGER_EVENTS_QUERY_KEY = ['publicTriggerEvents'];

const DEFAULT_LIMIT = 20;

export interface UsePublicTriggersParams extends Omit<PublicTriggerListParams, 'offset'> {
  timeRange?: TimeRange;
  /** Skip the per-trigger stats call (the "all time" window: the count is `totalEvents`). */
  skipStats?: boolean;
}

export function usePublicTriggers(params?: UsePublicTriggersParams) {
  const getPublicTriggers = getPublicTriggersUseCase(publicTriggerRepository);
  const { timeRange, skipStats, ...listParams } = params || {};

  return useInfiniteQuery({
    queryKey: [...PUBLIC_TRIGGERS_QUERY_KEY, params],
    queryFn: async ({ pageParam = 0 }) => {
      return getPublicTriggers({
        params: {
          ...listParams,
          limit: listParams?.limit ?? DEFAULT_LIMIT,
          offset: pageParam,
        },
        timeRange,
        skipStats,
      });
    },
    // Keep the previous page while a filter change is in flight, so the tag
    // vocabulary does not collapse to the selected tag.
    placeholderData: keepPreviousData,
    initialPageParam: 0,
    getNextPageParam: (lastPage) => {
      if (lastPage.hasMore) {
        return lastPage.offset + lastPage.limit;
      }
      return undefined;
    },
  });
}

export function usePublicTrigger(id: string) {
  return useQuery({
    queryKey: ['publicTrigger', id],
    queryFn: () => publicTriggerRepository.getById(id),
    enabled: !!id,
  });
}

/**
 * Public panes of a public trigger. Nothing is requested while the instance switch
 * is unknown or off (the endpoint answers 404 then). No retry: a 429 would feed itself.
 */
export function usePublicTriggerPanes(id: string) {
  const { publicTriggersEnabled, ready } = usePublicTriggersEnabled();

  return useQuery({
    queryKey: ['publicTriggerPanes', id],
    queryFn: () => publicTriggerRepository.getPanes(id),
    enabled: !!id && ready && publicTriggersEnabled,
    retry: false,
  });
}

export function usePublicTriggerStats(id: string, params?: StatsParams) {
  const getStats = getPublicTriggerStatsUseCase(publicTriggerRepository);

  return useQuery({
    queryKey: ['publicTriggerStats', id, params],
    queryFn: () => getStats(id, params),
    enabled: !!id,
  });
}

export function usePublicTriggerEvents(id: string, params?: TriggerEventsParams) {
  return useQuery({
    queryKey: [...PUBLIC_TRIGGER_EVENTS_QUERY_KEY, id, params],
    queryFn: () => publicTriggerRepository.getEvents(id, params),
    enabled: !!id,
  });
}

export function useCreatePublicEvent() {
  const queryClient = useQueryClient();
  const createEvent = createPublicEventUseCase(publicTriggerRepository);

  return useMutation({
    mutationFn: ({ triggerId, data }: { triggerId: string; data?: CreateEventRequest }) =>
      createEvent(triggerId, data),

    onMutate: async ({ triggerId }) => {
      // Cancel any outgoing refetches to prevent overwriting optimistic update
      await queryClient.cancelQueries({ queryKey: PUBLIC_TRIGGERS_QUERY_KEY });

      // Snapshot previous values for rollback
      const previousList = queryClient.getQueriesData<InfiniteData<PublicTriggersWithPagination>>({
        queryKey: PUBLIC_TRIGGERS_QUERY_KEY,
      });

      // Optimistic update: bump the list counters (in-range `count` and all-time
      // `totalEvents`) so the card reacts instantly. The public stream reduces
      // every source to plain "public" and cannot tell our own Fire from an
      // anonymous one, so a public SSE handler that also bumps this list would
      // count our fire twice. No page mounts both today: ExplorePage fires with
      // no public SSE. If they ever coexist, the over-count converges
      // on the next list refetch (mount/refocus).
      queryClient.setQueriesData<InfiniteData<PublicTriggersWithPagination>>(
        { queryKey: PUBLIC_TRIGGERS_QUERY_KEY },
        (old) => {
          if (!old) return old;
          return {
            ...old,
            pages: old.pages.map((page) => ({
              ...page,
              triggers: page.triggers.map((t: PublicTriggerWithStats) =>
                t.id === triggerId ? { ...t, count: t.count + 1, totalEvents: t.totalEvents + 1 } : t
              ),
            })),
          };
        }
      );

      return { previousList };
    },

    onError: (_err, { triggerId: _triggerId }, context) => {
      // Rollback optimistic updates on error
      if (context?.previousList) {
        context.previousList.forEach(([key, data]) => {
          queryClient.setQueryData(key, data);
        });
      }
    },

    // The SSE stream may be disconnected: refetch the authoritative recent list.
    onSuccess: (_data, { triggerId }) => {
      queryClient.invalidateQueries({ queryKey: [...PUBLIC_TRIGGER_EVENTS_QUERY_KEY, triggerId] });
    },

    // The public stream is the live source of truth for the trigger payload and
    // its stats while it is connected; when it is down those caches stay stale.
    // Invalidate on settle so a disconnected client refetches the authoritative
    // totals. These are replaces, not optimistic increments, so they cannot
    // double-count against the SSE batch_event when the stream is up. The list is
    // deliberately not invalidated: the ingest worker flushes on a 1s buffer, so
    // a refetch right after the 202 would return the pre-event total and visibly
    // undo the optimistic bump.
    onSettled: (_data, _error, { triggerId }) => {
      queryClient.invalidateQueries({ queryKey: ['publicTrigger', triggerId] });
      queryClient.invalidateQueries({ queryKey: ['publicTriggerStats', triggerId] });
    },
  });
}
