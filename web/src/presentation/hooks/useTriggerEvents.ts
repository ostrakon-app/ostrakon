import { useInfiniteQuery } from '@tanstack/react-query';
import { TriggerEventsResponse } from '../../domain/entities/Event';
import { eventRepository } from '../../infrastructure/repositories';
import { TimeRange, TIME_RANGE_TO_FROM } from '../../shared/constants/config';
import { CustomDateRange, formatDateForApi } from '../../shared/types/dateRange';
import { getTriggerEventsUseCase } from '../../shared/useCases/events';

export const TRIGGER_EVENTS_QUERY_KEY = ['triggerEvents'];

const DEFAULT_LIMIT = 50;

export interface UseTriggerEventsParams {
  timeRange: TimeRange;
  customRange?: CustomDateRange | null;
  sort?: 'asc' | 'desc';
  filter?: string;
  limit?: number;
}

export function useTriggerEvents(
  triggerId: string | undefined,
  params?: UseTriggerEventsParams
) {
  const getEvents = getTriggerEventsUseCase(eventRepository);

  const { timeRange = '24h', customRange, sort = 'desc', filter, limit = DEFAULT_LIMIT } = params || {};

  const getTimeParams = (): { from: string; to?: string } => {
    if (timeRange === 'custom' && customRange) {
      return {
        from: formatDateForApi(customRange.from),
        to: formatDateForApi(customRange.to),
      };
    }
    return {
      from: TIME_RANGE_TO_FROM[timeRange as Exclude<TimeRange, 'custom'>],
    };
  };

  return useInfiniteQuery({
    queryKey: [
      ...TRIGGER_EVENTS_QUERY_KEY,
      triggerId,
      timeRange,
      customRange?.from?.toISOString(),
      customRange?.to?.toISOString(),
      sort,
      filter,
    ],
    queryFn: async ({ pageParam }): Promise<TriggerEventsResponse> => {
      if (!triggerId) throw new Error('triggerId is required');
      const timeParams = getTimeParams();
      return getEvents(triggerId, {
        ...timeParams,
        sort,
        filter,
        limit,
        cursor: pageParam || undefined,
      });
    },
    initialPageParam: null as string | null,
    getNextPageParam: (lastPage) => {
      if (lastPage.hasMore && lastPage.nextCursor) {
        return lastPage.nextCursor;
      }
      return undefined;
    },
    enabled: !!triggerId && (timeRange !== 'custom' || !!customRange),
  });
}
