import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Group } from '../../domain/entities/Group';
import { TriggerEvent } from '../../domain/entities/SSEEvent';
import { EventMode, TriggerWithStats } from '../../domain/entities/Trigger';
import {
  buildGroupedRows,
  buildHourlyChart,
  computeDashboardKpis,
  hourSlot,
} from '../../domain/models/dashboardModel';
import { useBatchedTriggerEvent } from '../hooks/useBatchedTriggerEvent';
import { useGroups } from '../hooks/useGroups';
import { useSSEAllEvents } from '../hooks/useSSE';
import { useTriggers } from '../hooks/useTriggers';
import { computeEventsPerMinute, useSSEStatusStore } from '../stores/sseStatusStore';

const DASHBOARD_STATS = { from: 'now-24h', interval: '1h' };
const FEED_LIMIT = 50;
const RATE_TICK_MS = 30_000;
const NO_TRIGGERS: TriggerWithStats[] = [];
const NO_GROUPS: Group[] = [];

export function useDashboardViewModel() {
  const { t } = useTranslation('dashboard');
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
  // hour changes, so the chart/table memos keyed on it do not recompute (and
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

  useSSEAllEvents({ onEvent: handleSSEEvent });

  const triggerList = triggers ?? NO_TRIGGERS;
  const groupList = groups ?? NO_GROUPS;

  const ungroupedLabel = t('chart.ungrouped');
  const ungroupedColor = 'var(--color-primary)';

  const kpis = useMemo(() => computeDashboardKpis(triggerList), [triggerList]);

  const chart = useMemo(
    () => buildHourlyChart(triggerList, groupList, hourNow.getTime(), ungroupedLabel, ungroupedColor),
    [triggerList, groupList, hourNow, ungroupedLabel, ungroupedColor],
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
    groupRows,
    feed,
    handleTrigger,
  };
}
