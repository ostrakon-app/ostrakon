import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Group } from '../../domain/entities/Group';
import { TriggerBatchEvent, TriggerEvent } from '../../domain/entities/SSEEvent';
import { EventMode, TriggerWithStats } from '../../domain/entities/Trigger';
import {
  buildChart,
  buildChartSeries,
  buildGroupedRows,
  computeDashboardKpis,
  hourSlot,
} from '../../domain/models/dashboardModel';
import {
  allowedIntervals,
  ChartType,
  INTERVAL_MS,
  minIntervalForRange,
  resolveInterval,
  StatsInterval,
  TimeRange,
  TIME_RANGE_TO_FROM,
  TIME_RANGE_TO_INTERVAL,
  TIME_RANGE_TO_MS,
} from '../../shared/constants/config';
import {
  CustomDateRange,
  formatDateForApi,
  formatDateForInput,
  parseDateFromInput,
} from '../../shared/types/dateRange';import { useBatchedTriggerEvent } from '../hooks/useBatchedTriggerEvent';
import { useGroups } from '../hooks/useGroups';
import { useSSEAllEvents } from '../hooks/useSSE';
import { useTriggers } from '../hooks/useTriggers';
import { computeEventsPerMinute, useSSEStatusStore } from '../stores/sseStatusStore';

// The KPI row, the table and the sparklines are anchored on 24h/hourly; the
// chart card carries its own range and interval.
const DASHBOARD_STATS = { from: 'now-24h', interval: '1h' };
const DEFAULT_RANGE = '24h' as const satisfies TimeRange;
const DEFAULT_INTERVAL: StatsInterval = '1h';
const CUSTOM_RANGE_DAYS = 7;
const FEED_LIMIT = 50;
const RATE_TICK_MS = 30_000;
const NO_TRIGGERS: TriggerWithStats[] = [];
const NO_GROUPS: Group[] = [];

export type ChartIntervalUnit = 'minute' | 'hour' | 'day' | 'week' | 'month';

const INTERVAL_UNIT: Record<StatsInterval, ChartIntervalUnit> = {
  '1m': 'minute',
  '5m': 'minute',
  '15m': 'minute',
  '30m': 'minute',
  '1h': 'hour',
  '6h': 'hour',
  '12h': 'hour',
  '1d': 'day',
  '7d': 'week',
  '30d': 'month',
};

const DAY_MS = 86_400_000;

export function useDashboardViewModel() {
  const { t, i18n } = useTranslation('dashboard');
  const {
    data: triggers,
    isLoading: isLoadingTriggers,
    error: triggersError,
    refetch: refetchTriggers,
  } = useTriggers(undefined, DASHBOARD_STATS);
  const {
    data: groups,
    isLoading: isLoadingGroups,
    error: groupsError,
    refetch: refetchGroups,
  } = useGroups();
  const { trigger } = useBatchedTriggerEvent(300);

  // Ticking clock for the "right now" rate. `hourNow` only advances when the
  // hour changes, so the table memos keyed on it do not recompute (and
  // re-animate) on every 30s tick.
  const [now, setNow] = useState(() => new Date());
  const [hourNow, setHourNow] = useState(() => new Date());
  useEffect(() => {
    const id = setInterval(() => {
      const next = new Date();
      setNow(next);
      setHourNow((prev) => (hourSlot(prev) === hourSlot(next) ? prev : next));
    }, RATE_TICK_MS);
    return () => clearInterval(id);
  }, []);

  const nowMs = now.getTime();

  const eventTimestamps = useSSEStatusStore((s) => s.eventTimestamps);

  // Live stream feed + per-trigger "last event" timestamps, fed by SSE.
  const [feed, setFeed] = useState<TriggerEvent[]>([]);
  const [lastSeenByTrigger, setLastSeenByTrigger] = useState<Record<string, string>>({});

  const handleSSEEvent = useCallback((event: TriggerEvent) => {
    setFeed((prev) => [event, ...prev].slice(0, FEED_LIMIT));
    setLastSeenByTrigger((prev) => ({ ...prev, [event.triggerId]: event.eventTime }));
  }, []);

  // The ingest worker aggregates events per trigger, so the all-events stream
  // only carries `batch_event` messages. A batch still means "this trigger just
  // fired": surface it in the feed and move its LAST timestamp.
  const handleSSEBatchEvent = useCallback(
    (batch: TriggerBatchEvent) => {
      handleSSEEvent({
        triggerId: batch.triggerId,
        eventTime: batch.eventTime,
        metadata: {},
        source: {
          type: batch.source.type,
          accountId: batch.source.accountId ?? '',
          authType: batch.source.authType,
        },
      });
    },
    [handleSSEEvent],
  );

  useSSEAllEvents({ onEvent: handleSSEEvent, onBatchEvent: handleSSEBatchEvent });

  const triggerList = triggers ?? NO_TRIGGERS;
  const groupList = groups ?? NO_GROUPS;

  const ungroupedLabel = t('chart.ungrouped');
  const ungroupedColor = 'var(--color-primary)';

  const kpis = useMemo(() => computeDashboardKpis(triggerList), [triggerList]);

  // --- Chart window controls ------------------------------------------------
  const [timeRange, setTimeRange] = useState<TimeRange>(DEFAULT_RANGE);
  const [chartInterval, setChartInterval] = useState<StatsInterval>(DEFAULT_INTERVAL);
  const [chartType, setChartType] = useState<ChartType>('bar');
  const [customFrom, setCustomFrom] = useState(() =>
    formatDateForInput(new Date(Date.now() - CUSTOM_RANGE_DAYS * DAY_MS)),
  );
  const [customTo, setCustomTo] = useState(() => formatDateForInput(new Date()));

  const customRange = useMemo<CustomDateRange | null>(() => {
    if (timeRange !== 'custom') return null;
    const from = parseDateFromInput(customFrom);
    const to = parseDateFromInput(customTo);
    if (Number.isNaN(from.getTime()) || Number.isNaN(to.getTime())) return null;
    to.setHours(23, 59, 59, 999);
    return from <= to ? { from, to } : { from, to: new Date(from.getTime() + DAY_MS - 1) };
  }, [timeRange, customFrom, customTo]);

  const minInterval = minIntervalForRange(timeRange, customRange);
  const intervalOptions = useMemo(() => allowedIntervals(minInterval), [minInterval]);
  const effectiveInterval = resolveInterval(chartInterval, minInterval);
  const intervalMs = INTERVAL_MS[effectiveInterval];

  // `custom` without a usable date pair falls back to the default window.
  const isCustomWindow = timeRange === 'custom' && customRange !== null;
  const relativeRange = timeRange === 'custom' ? DEFAULT_RANGE : timeRange;

  const chartParams = useMemo(() => {
    if (isCustomWindow && customRange) {
      return {
        from: formatDateForApi(customRange.from),
        to: formatDateForApi(customRange.to),
        interval: effectiveInterval,
      };
    }
    return { from: TIME_RANGE_TO_FROM[relativeRange], interval: effectiveInterval };
  }, [isCustomWindow, customRange, relativeRange, effectiveInterval]);

  // A second stats query only fires when the chart leaves the 24h/hourly
  // window; at the default window both calls share one cache entry.
  const {
    data: chartTriggers,
    isLoading: isChartLoading,
    error: chartError,
    refetch: refetchChart,
  } = useTriggers(undefined, chartParams);

  const intervalUnit = INTERVAL_UNIT[effectiveInterval];

  const formatSlot = useCallback(
    (slotMs: number) => {
      const date = new Date(slotMs);
      if (intervalMs < DAY_MS) {
        return new Intl.DateTimeFormat(i18n.language, {
          hour: '2-digit',
          minute: '2-digit',
          hourCycle: 'h23',
        }).format(date);
      }
      // Buckets are UTC-origin, so a local formatter would show the previous
      // day west of UTC.
      return new Intl.DateTimeFormat(i18n.language, {
        day: '2-digit',
        month: '2-digit',
        timeZone: 'UTC',
      }).format(date);
    },
    [intervalMs, i18n.language],
  );

  // Snap the moving edge to the bucket grid so the axis only moves when a new
  // bucket starts, not on every 30s tick. Kept as a scalar so the chart memos
  // below do not rebuild (and re-animate) on each tick.
  const bucketAlignedNow = useMemo(
    () => Math.floor(nowMs / intervalMs) * intervalMs,
    [nowMs, intervalMs],
  );

  const chartWindow = useMemo(() => {
    if (isCustomWindow && customRange) {
      return {
        fromMs: customRange.from.getTime(),
        toMs: customRange.to.getTime(),
        intervalMs,
      };
    }
    return {
      fromMs: bucketAlignedNow - TIME_RANGE_TO_MS[relativeRange],
      toMs: bucketAlignedNow,
      intervalMs,
    };
  }, [bucketAlignedNow, intervalMs, isCustomWindow, customRange, relativeRange]);

  const chartSeries = useMemo(
    () => buildChartSeries(triggerList, groupList, ungroupedLabel, ungroupedColor),
    [triggerList, groupList, ungroupedLabel, ungroupedColor],
  );

  // Never plot another window's buckets: the page shows a skeleton until the
  // query for the selected window resolves.
  const chartData = useMemo(
    () =>
      chartTriggers
        ? buildChart(
            chartTriggers,
            groupList,
            chartWindow,
            ungroupedLabel,
            ungroupedColor,
            formatSlot,
          ).data
        : [],
    [chartTriggers, groupList, chartWindow, ungroupedLabel, ungroupedColor, formatSlot],
  );

  const chart = useMemo(() => ({ data: chartData, series: chartSeries }), [chartData, chartSeries]);

  const chartWindowLabel = useMemo(() => {
    const cadence = t(`chart.cadence.${intervalUnit}`);
    if (isCustomWindow && customRange) {
      const formatDay = new Intl.DateTimeFormat(i18n.language, {
        day: '2-digit',
        month: 'short',
        year: 'numeric',
      });
      return t('chart.customWindow', {
        from: formatDay.format(customRange.from),
        to: formatDay.format(customRange.to),
        cadence,
      });
    }
    return t('chart.window', {
      range: t(`chart.rangeLabels.${relativeRange}`),
      cadence,
    });
  }, [isCustomWindow, customRange, intervalUnit, relativeRange, i18n.language, t]);

  const handleTimeRangeChange = useCallback(
    (range: TimeRange) => {
      setTimeRange(range);
      setChartInterval(
        range === 'custom'
          ? minIntervalForRange('custom', customRange)
          : (TIME_RANGE_TO_INTERVAL[range] as StatsInterval),
      );
    },
    [customRange],
  );

  const groupRows = useMemo(
    () =>
      buildGroupedRows(
        triggerList,
        groupList,
        lastSeenByTrigger,
        hourNow.getTime(),
        ungroupedLabel,
        ungroupedColor,
      ),
    [triggerList, groupList, lastSeenByTrigger, hourNow, ungroupedLabel, ungroupedColor],
  );

  const eventsPerMinute = computeEventsPerMinute(eventTimestamps, nowMs);

  const handleTrigger = useCallback(
    (triggerId: string, eventMode?: EventMode) => trigger(triggerId, undefined, eventMode),
    [trigger],
  );

  const refetch = useCallback(() => {
    refetchTriggers();
    refetchGroups();
  }, [refetchTriggers, refetchGroups]);

  return {
    triggers: triggerList,
    groups: groupList,
    isLoading: isLoadingTriggers || isLoadingGroups,
    error: triggersError ?? groupsError,
    refetch,
    kpis,
    eventsPerMinute,
    chart,
    isChartLoading,
    chartError,
    refetchChart,
    chartType,
    setChartType,
    chartWindowLabel,
    intervalUnit,
    intervalOptions,
    effectiveInterval,
    timeRange,
    handleTimeRangeChange,
    setChartInterval,
    customFrom,
    setCustomFrom,
    customTo,
    setCustomTo,
    groupRows,
    feed,
    handleTrigger,
  };
}
