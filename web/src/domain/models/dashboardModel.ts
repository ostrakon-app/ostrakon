import { resolveChartColor } from '../../shared/utils/chartColor';
import { Group } from '../entities/Group';
import { BucketResponse } from '../entities/Stats';
import { TriggerWithStats } from '../entities/Trigger';
import { buildSlots } from './chartSlots';
import type { ChartWindow } from './chartSlots';

export type { ChartWindow } from './chartSlots';

const HOUR_MS = 3_600_000;

export interface DashboardSeries {
  key: string;
  label: string;
  color: string;
}

export interface DashboardDatum {
  label: string;
  [key: string]: string | number;
}

/** `null` counts are unknown (a trigger has no stats), never 0. */
export interface DashboardKpis {
  eventsToday: number | null;
  activeTriggers: number | null;
  busiestToday: string | null;
  busiestCount: number;
}

export interface DashboardTriggerRow {
  trigger: TriggerWithStats;
  count24h: number | null;
  trend12h: number[];
  lastEventAt: string | null;
}

export interface DashboardGroupRow {
  group: Group | null;
  label: string;
  color: string;
  icon: string | null;
  count24h: number | null;
  totalEvents: number;
  triggers: DashboardTriggerRow[];
}

/** Truncate an epoch timestamp to the start of its hour (local time). */
export function hourSlotMs(ms: number): number {
  const slot = new Date(ms);
  slot.setMinutes(0, 0, 0);
  return slot.getTime();
}

/** Truncate a date to the start of its hour (local time). */
export function hourSlot(date: Date): number {
  return hourSlotMs(date.getTime());
}

/** Hour slots for the last `count` hours, oldest first, ending at `nowMs`. */
export function buildHourSlots(nowMs: number, count: number): number[] {
  const latest = hourSlotMs(nowMs);
  return Array.from({ length: count }, (_, i) => latest - (count - 1 - i) * HOUR_MS);
}

/** Zero-filled counts for a trigger's buckets aligned to the given slots. */
export function buildSparkline(buckets: BucketResponse[], nowMs: number, count: number): number[] {
  const slots = buildHourSlots(nowMs, count);
  const indexBySlot = new Map(slots.map((slot, index) => [slot, index]));
  const counts = new Array<number>(count).fill(0);

  for (const bucket of buckets) {
    const index = indexBySlot.get(hourSlotMs(new Date(bucket.time).getTime()));
    if (index !== undefined) counts[index] += bucket.count;
  }

  return counts;
}

/** Timestamp of the most recent non-empty bucket, or null when the trigger is idle. */
export function lastNonZeroBucketTime(buckets: BucketResponse[]): string | null {
  for (let i = buckets.length - 1; i >= 0; i -= 1) {
    if (buckets[i].count > 0) return buckets[i].time;
  }
  return null;
}

function count24h(trigger: TriggerWithStats): number {
  return trigger.count || 0;
}

/** Sum of the 24h counts, `null` as soon as one trigger has no stats (a partial sum would read as a real total). */
function sumCount24h(triggers: TriggerWithStats[]): number | null {
  if (triggers.some((trigger) => trigger.statsUnavailable)) return null;
  return triggers.reduce((sum, trigger) => sum + count24h(trigger), 0);
}

export function computeDashboardKpis(triggers: TriggerWithStats[]): DashboardKpis {
  let eventsToday = 0;
  let activeTriggers = 0;
  let busiest: TriggerWithStats | null = null;
  const unknown = triggers.some((trigger) => trigger.statsUnavailable);

  for (const trigger of triggers) {
    const count = count24h(trigger);
    eventsToday += count;
    if (count > 0) activeTriggers += 1;
    if (!busiest || count > count24h(busiest)) busiest = trigger;
  }

  // One unknown trigger can be the busiest or an active one: nothing is claimed.
  if (unknown) {
    return { eventsToday: null, activeTriggers: null, busiestToday: null, busiestCount: 0 };
  }

  return {
    eventsToday,
    activeTriggers,
    busiestToday: busiest && count24h(busiest) > 0 ? busiest.name : null,
    busiestCount: busiest ? count24h(busiest) : 0,
  };
}

/** Series membership only depends on the triggers' groups, never on the window. */
export function buildChartSeries(
  triggers: TriggerWithStats[],
  groups: Group[],
  ungroupedLabel: string,
  ungroupedColor: string,
): DashboardSeries[] {
  const UNGROUPED_KEY = '__ungrouped__';
  const groupById = new Map(groups.map((group) => [group.id, group]));

  const series: DashboardSeries[] = groups
    .filter((group) => triggers.some((trigger) => trigger.groupId === group.id))
    .map((group) => ({ key: group.id, label: group.name, color: resolveChartColor(group.color).cssVar }));

  const hasUngrouped = triggers.some(
    (trigger) => !trigger.groupId || !groupById.has(trigger.groupId),
  );
  if (hasUngrouped) {
    series.push({ key: UNGROUPED_KEY, label: ungroupedLabel, color: ungroupedColor });
  }

  return series;
}

export function buildChart(
  triggers: TriggerWithStats[],
  groups: Group[],
  window: ChartWindow,
  ungroupedLabel: string,
  ungroupedColor: string,
  formatSlot: (slotMs: number) => string,
): { data: DashboardDatum[]; series: DashboardSeries[] } {
  const groupById = new Map(groups.map((group) => [group.id, group]));
  const UNGROUPED_KEY = '__ungrouped__';

  const series = buildChartSeries(triggers, groups, ungroupedLabel, ungroupedColor);

  const bucketTimes: number[] = [];
  for (const trigger of triggers) {
    for (const bucket of trigger.buckets) {
      const time = new Date(bucket.time).getTime();
      if (!Number.isNaN(time)) bucketTimes.push(time);
    }
  }

  const slots = buildSlots(window, bucketTimes);
  const indexBySlot = new Map(slots.map((slot, index) => [slot, index]));

  const data: DashboardDatum[] = slots.map((slot) => {
    const datum: DashboardDatum = { label: formatSlot(slot) };
    for (const entry of series) datum[entry.key] = 0;
    return datum;
  });

  for (const trigger of triggers) {
    const key = trigger.groupId && groupById.has(trigger.groupId) ? trigger.groupId : UNGROUPED_KEY;
    for (const bucket of trigger.buckets) {
      const index = indexBySlot.get(new Date(bucket.time).getTime());
      if (index === undefined) continue;
      data[index][key] = (data[index][key] as number) + bucket.count;
    }
  }

  return { data, series };
}

export function buildGroupedRows(
  triggers: TriggerWithStats[],
  groups: Group[],
  lastSeenByTrigger: Record<string, string>,
  nowMs: number,
  ungroupedLabel: string,
  ungroupedColor: string,
): DashboardGroupRow[] {
  const groupById = new Map(groups.map((group) => [group.id, group]));
  const rows: DashboardGroupRow[] = [];

  const toTriggerRow = (trigger: TriggerWithStats): DashboardTriggerRow => ({
    trigger,
    count24h: trigger.statsUnavailable ? null : count24h(trigger),
    trend12h: buildSparkline(trigger.buckets, nowMs, 12),
    // Prefer the precise SSE timestamp, fall back to the last non-empty hourly bucket.
    lastEventAt: lastSeenByTrigger[trigger.id] ?? lastNonZeroBucketTime(trigger.buckets),
  });

  for (const group of groups) {
    const groupTriggers = triggers.filter((trigger) => trigger.groupId === group.id);
    if (groupTriggers.length === 0) continue;
    rows.push({
      group,
      label: group.name,
      color: resolveChartColor(group.color).cssVar,
      icon: group.icon,
      count24h: sumCount24h(groupTriggers),
      totalEvents: groupTriggers.reduce((sum, trigger) => sum + trigger.totalEvents, 0),
      triggers: groupTriggers.map(toTriggerRow),
    });
  }

  const ungrouped = triggers.filter(
    (trigger) => !trigger.groupId || !groupById.has(trigger.groupId),
  );
  if (ungrouped.length > 0) {
    rows.push({
      group: null,
      label: ungroupedLabel,
      color: ungroupedColor,
      icon: null,
      count24h: sumCount24h(ungrouped),
      totalEvents: ungrouped.reduce((sum, trigger) => sum + trigger.totalEvents, 0),
      triggers: ungrouped.map(toTriggerRow),
    });
  }

  return rows;
}
