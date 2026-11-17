import { useCallback, useMemo, useState } from 'react';
import {
  allowedIntervals,
  ChartType,
  minIntervalForRange,
  resolveInterval,
  StatsInterval,
  TimeRange,
  TIME_RANGE_TO_FROM,
  TIME_RANGE_TO_INTERVAL,
} from '../../shared/constants/config';
import { CustomDateRange, formatDateForApi } from '../../shared/types/dateRange';
import type { PageRangeState } from './usePageRange';

const DEFAULT_RANGE = '24h' as const;
const DEFAULT_INTERVAL: StatsInterval = '1h';
const DEFAULT_CHART_TYPE: ChartType = 'bar';

export interface ChartQueryParams {
  from: string;
  to?: string;
  interval: StatsInterval;
}

interface ChartControlsDefaults {
  timeRange?: TimeRange;
  customRange?: CustomDateRange | null;
  interval?: StatsInterval;
  chartType?: ChartType;
}

export interface UseChartControlsOptions {
  defaults?: ChartControlsDefaults;
  /** URL-backed page range: replaces the local range state; the interval is clamped to it. */
  range?: PageRangeState;
}

/**
 * Single source of truth for a chart's controls: the selected time range,
 * optional custom range, bucket interval and chart type. Changing the range
 * re-adjusts the interval when it is no longer allowed for the new window.
 */
export function useChartControls(options: UseChartControlsOptions = {}) {
  const { defaults, range: pageRange } = options;

  // A custom range default only makes sense on the custom window, so fall back
  // to it when no explicit time range is given.
  const initialTimeRange: TimeRange =
    defaults?.timeRange ?? (defaults?.customRange ? 'custom' : DEFAULT_RANGE);

  const [localTimeRange, setTimeRangeState] = useState<TimeRange>(initialTimeRange);
  const [localCustomRange, setCustomRangeState] = useState<CustomDateRange | null>(
    defaults?.customRange ?? null,
  );
  const [requestedInterval, setRequestedInterval] = useState<StatsInterval>(
    defaults?.interval ?? DEFAULT_INTERVAL,
  );
  const [chartType, setChartType] = useState<ChartType>(defaults?.chartType ?? DEFAULT_CHART_TYPE);

  const timeRange = pageRange?.timeRange ?? localTimeRange;
  const customRange = pageRange ? pageRange.customRange : localCustomRange;

  const minInterval = minIntervalForRange(timeRange, customRange);
  const intervalOptions = useMemo(() => allowedIntervals(minInterval), [minInterval]);
  const interval = resolveInterval(requestedInterval, minInterval);

  const setLocalTimeRange = useCallback(
    (range: TimeRange) => {
      setTimeRangeState(range);
      setRequestedInterval((prev) => {
        const nextMin = minIntervalForRange(range, customRange);
        if (allowedIntervals(nextMin).includes(prev)) return prev;
        return range === 'custom'
          ? nextMin
          : (TIME_RANGE_TO_INTERVAL[range as Exclude<TimeRange, 'custom'>] as StatsInterval);
      });
    },
    [customRange],
  );

  const setLocalCustomRange = useCallback(
    (range: CustomDateRange) => {
      setCustomRangeState(range);
      setRequestedInterval((prev) => {
        const nextMin = minIntervalForRange(timeRange, range);
        if (allowedIntervals(nextMin).includes(prev)) return prev;
        return nextMin;
      });
    },
    [timeRange],
  );

  const setTimeRange = pageRange?.setTimeRange ?? setLocalTimeRange;
  const setCustomRange = pageRange?.setCustomRange ?? setLocalCustomRange;

  const setInterval = useCallback((next: StatsInterval) => {
    setRequestedInterval(next);
  }, []);

  const queryParams = useMemo<ChartQueryParams>(() => {
    if (timeRange === 'custom' && customRange) {
      return {
        from: formatDateForApi(customRange.from),
        to: formatDateForApi(customRange.to),
        interval,
      };
    }
    const relativeRange: Exclude<TimeRange, 'custom'> =
      timeRange === 'custom' ? DEFAULT_RANGE : timeRange;
    return { from: TIME_RANGE_TO_FROM[relativeRange], interval };
  }, [timeRange, customRange, interval]);

  return {
    timeRange,
    setTimeRange,
    customRange,
    setCustomRange,
    interval,
    setInterval,
    chartType,
    setChartType,
    minInterval,
    intervalOptions,
    queryParams,
  };
}

export type ChartControlsState = ReturnType<typeof useChartControls>;
