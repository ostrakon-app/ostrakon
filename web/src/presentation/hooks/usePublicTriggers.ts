import { useInfiniteQuery, useQuery, useMutation, useQueryClient, InfiniteData, keepPreviousData } from '@tanstack/react-query';
import { TriggerEventsParams } from '../../domain/entities/Event';
import { StatsResponse } from '../../domain/entities/Stats';
import { PublicTriggerListParams, CreateEventRequest, PublicTriggerWithStats } from '../../domain/entities/Trigger';
import { StatsParams } from '../../domain/repositories/EventRepository';
import { publicTriggerRepository } from '../../infrastructure/repositories';
import { TimeRange } from '../../shared/constants/config';
import { PublicTriggersWithPagination,
  getPublicTriggersUseCase,
  getPublicTriggerStatsUseCase,
  createPublicEventUseCase } from '../../shared/useCases/publicTriggers';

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
      await queryClient.cancelQueries({ queryKey: ['publicTriggerStats', triggerId] });
      await queryClient.cancelQueries({ queryKey: PUBLIC_TRIGGERS_QUERY_KEY });

      // Snapshot previous values for rollback
      const previousStats = queryClient.getQueriesData<StatsResponse>({
        queryKey: ['publicTriggerStats', triggerId],
      });
      const previousList = queryClient.getQueriesData<InfiniteData<PublicTriggersWithPagination>>({
        queryKey: PUBLIC_TRIGGERS_QUERY_KEY,
      });

      // Optimistic update: increment stats total
      queryClient.setQueriesData<StatsResponse>(
        { queryKey: ['publicTriggerStats', triggerId] },
        (old) => (old ? { ...old, total: old.total + 1 } : old)
      );

      // Optimistic update: increment count in triggers list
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

      return { previousStats, previousList };
    },

    onError: (_err, { triggerId: _triggerId }, context) => {
      // Rollback optimistic updates on error
      if (context?.previousStats) {
        context.previousStats.forEach(([key, data]) => {
          queryClient.setQueryData(key, data);
        });
      }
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
  });
}
