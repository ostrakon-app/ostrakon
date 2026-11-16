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
  INTERVAL_MS,
  StatsInterval,
  TimeRange,
  TIME_RANGE_TO_MS,
} from '../../shared/constants/config';
import { useBatchedTriggerEvent } from '../hooks/useBatchedTriggerEvent';
import { useChartControls } from '../hooks/useChartControls';
import { useGroups } from '../hooks/useGroups';
import { useSSEAllEvents } from '../hooks/useSSE';
import { useTriggers } from '../hooks/useTriggers';
import { computeEventsPerMinute, useSSEStatusStore } from '../stores/sseStatusStore';

// The KPI row, the table and the sparklines are anchored on 24h/hourly; the
// chart card carries its own range and interval.
const DASHBOARD_STATS = { from: 'now-24h', interval: '1h' };
const DEFAULT_RANGE = '24h' as const satisfies TimeRange;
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
    // Only advance the "last seen" timestamp when the event is newer: a batch
    // can arrive after a fresher one (e.g. the own/public split of a mixed
    // flush), and an older event must not drag the table label backwards.
    // Compare in epoch: lexicographic ordering of RFC3339Nano strings is wrong
    // when the fractional-second precision differs ("...00Z" sorts after
    // "...00.900Z" because 'Z' > '.'), even though it is the older instant.
    setLastSeenByTrigger((prev) => {
      const current = prev[event.triggerId];
      if (current !== undefined && Date.parse(current) >= Date.parse(event.eventTime)) return prev;
      return { ...prev, [event.triggerId]: event.eventTime };
    });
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

  // The list is intact but its stats are not: a retry bar, "—" in the counters.
  // `statsPartial` is the milder case (stats capped or skipped for some triggers).
  const statsError = triggerList.some((entry) => entry.statsFailed);
  const statsPartial = !statsError && triggerList.some((entry) => entry.statsUnavailable);

  const kpis = useMemo(() => computeDashboardKpis(triggerList), [triggerList]);

  // --- Chart window controls ------------------------------------------------
  const controls = useChartControls();

  const intervalMs = INTERVAL_MS[controls.interval];

  // `custom` without a usable date pair falls back to the default window.
  const isCustomWindow = controls.timeRange === 'custom' && controls.customRange !== null;
  const relativeRange = controls.timeRange === 'custom' ? DEFAULT_RANGE : controls.timeRange;

  const chartParams = controls.queryParams;

  // A second stats query only fires when the chart leaves the 24h/hourly
  // window; at the default window both calls share one cache entry.
  const {
    data: chartTriggers,
    isLoading: isChartLoading,
    error: chartQueryError,
    refetch: refetchChart,
  } = useTriggers(undefined, chartParams);

  // A failed stats call no longer fails the list query: it returns the triggers
  // flagged `statsFailed`. Plotting those (no buckets) would draw a flat zero
  // chart, so it surfaces as the chart error instead.
  const chartError =
    chartQueryError ??
    (chartTriggers?.some((entry) => entry.statsFailed) ? new Error('chart stats unavailable') : null);

  const intervalUnit = INTERVAL_UNIT[controls.interval];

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
    if (isCustomWindow && controls.customRange) {
      return {
        fromMs: controls.customRange.from.getTime(),
        toMs: controls.customRange.to.getTime(),
        intervalMs,
      };
    }
    return {
      fromMs: bucketAlignedNow - TIME_RANGE_TO_MS[relativeRange],
      toMs: bucketAlignedNow,
      intervalMs,
    };
  }, [bucketAlignedNow, intervalMs, isCustomWindow, controls.customRange, relativeRange]);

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
    if (isCustomWindow && controls.customRange) {
      const formatDay = new Intl.DateTimeFormat(i18n.language, {
        day: '2-digit',
        month: 'short',
        year: 'numeric',
      });
      return t('chart.customWindow', {
        from: formatDay.format(controls.customRange.from),
        to: formatDay.format(controls.customRange.to),
        cadence,
      });
    }
    return t('chart.window', {
      range: t(`chart.rangeLabels.${relativeRange}`),
      cadence,
    });
  }, [isCustomWindow, controls.customRange, intervalUnit, relativeRange, i18n.language, t]);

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
    statsError,
    statsPartial,
    kpis,
    eventsPerMinute,
    chart,
    isChartLoading,
    chartError,
    refetchChart,
    controls,
    chartWindowLabel,
    intervalUnit,
    groupRows,
    feed,
    handleTrigger,
  };
}
