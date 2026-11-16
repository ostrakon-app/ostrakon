import type { ScopedStats } from '@/domain/entities/Stats';
import {
  PublicTriggerListParams,
  PublicTriggerWithStats,
} from '@/domain/entities/Trigger';
import { enrichPublicTriggerWithStats } from '@/domain/models/publicTriggerModel';
import { PublicTriggerRepository } from '@/domain/repositories/PublicTriggerRepository';
import { TimeRange, TIME_RANGE_TO_FROM, TIME_RANGE_TO_INTERVAL } from '@/shared/constants/config';

export interface PublicTriggersWithPagination {
  triggers: PublicTriggerWithStats[];
  total: number;
  limit: number;
  offset: number;
  hasMore: boolean;
  /** The stats request failed: the page is intact, every trigger is flagged unavailable. */
  statsError: boolean;
  /** The stats request was capped server-side: some triggers have no stats. */
  statsTruncated: boolean;
}

export interface GetPublicTriggersOptions {
  params?: PublicTriggerListParams;
  timeRange?: TimeRange;
  /** Skip the stats call (the "all time" window: the count is `totalEvents`). */
  skipStats?: boolean;
}

export const getPublicTriggersUseCase = (
  publicTriggerRepository: PublicTriggerRepository
) => {
  return async (
    options?: GetPublicTriggersOptions | PublicTriggerListParams,
    statsInterval?: string
  ): Promise<PublicTriggersWithPagination> => {
    // Support both old signature (params, statsInterval) and new signature (options)
    let params: PublicTriggerListParams | undefined;
    let timeRange: TimeRange | undefined;
    let skipStats = false;

    if (options && 'params' in options) {
      // New signature with options object
      params = options.params;
      timeRange = options.timeRange;
      skipStats = options.skipStats ?? false;
    } else {
      // Legacy signature
      params = options as PublicTriggerListParams | undefined;
    }

    const response = await publicTriggerRepository.getAll(params);

    // Calculate stats params based on timeRange
    const interval = timeRange && timeRange !== 'custom' ? TIME_RANGE_TO_INTERVAL[timeRange] : (statsInterval || '1h');
    const from = timeRange && timeRange !== 'custom' ? TIME_RANGE_TO_FROM[timeRange] : undefined;

    // Unbounded window: the payload already carries the all-time count, so
    // skip the stats call. Otherwise one call for the whole page. A failure does
    // not fail the list: the page comes back with `statsError` and every trigger
    // flagged unavailable (never flat sparklines or 0 counts).
    let stats: ScopedStats | null = null;
    let statsError = false;
    if (!skipStats && response.triggers.length > 0) {
      try {
        stats = await publicTriggerRepository.getScopedStats(
          response.triggers.map((trigger) => trigger.id),
          { interval, from }
        );
      } catch {
        statsError = true;
      }
    }

    const triggersWithStats = response.triggers.map((trigger) => {
      if (statsError) {
        return { ...enrichPublicTriggerWithStats(trigger, []), statsUnavailable: true };
      }
      if (!stats) {
        return { ...enrichPublicTriggerWithStats(trigger, []), count: trigger.totalEvents };
      }
      // A trigger the call skipped has no entry: unknown, not 0 events.
      const buckets = stats.triggers[trigger.id];
      return buckets
        ? enrichPublicTriggerWithStats(trigger, buckets)
        : { ...enrichPublicTriggerWithStats(trigger, []), statsUnavailable: true };
    });

    return {
      triggers: triggersWithStats,
      total: response.total,
      limit: response.limit,
      offset: response.offset,
      hasMore: response.offset + response.triggers.length < response.total,
      statsError,
      statsTruncated: stats?.truncated ?? false,
    };
  };
};
