import { Group } from '../entities/Group';
import { BucketResponse } from '../entities/Stats';
import { TriggerWithStats } from '../entities/Trigger';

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

export interface DashboardKpis {
  eventsToday: number;
  activeTriggers: number;
  busiestToday: string | null;
}

export interface DashboardTriggerRow {
  trigger: TriggerWithStats;
  count24h: number;
  trend12h: number[];
  lastEventAt: string | null;
}

export interface DashboardGroupRow {
  group: Group | null;
  label: string;
  color: string;
  icon: string | null;
  count24h: number;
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

/** "14:00" style label for an hour slot. */
export function hourLabel(slot: number): string {
  const hours = new Date(slot).getHours().toString().padStart(2, '0');
  return `${hours}:00`;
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

export function computeDashboardKpis(triggers: TriggerWithStats[]): DashboardKpis {
  let eventsToday = 0;
  let activeTriggers = 0;
  let busiest: TriggerWithStats | null = null;

  for (const trigger of triggers) {
    const count = count24h(trigger);
    eventsToday += count;
    if (count > 0) activeTriggers += 1;
    if (!busiest || count > count24h(busiest)) busiest = trigger;
  }

  return {
    eventsToday,
    activeTriggers,
    busiestToday: busiest && count24h(busiest) > 0 ? busiest.name : null,
  };
}

export function buildHourlyChart(
  triggers: TriggerWithStats[],
  groups: Group[],
  nowMs: number,
  ungroupedLabel: string,
  ungroupedColor: string,
): { data: DashboardDatum[]; series: DashboardSeries[] } {
  const groupById = new Map(groups.map((group) => [group.id, group]));
  const UNGROUPED_KEY = '__ungrouped__';

  const series: DashboardSeries[] = groups
    .filter((group) => triggers.some((trigger) => trigger.groupId === group.id))
    .map((group) => ({ key: group.id, label: group.name, color: group.color }));

  const hasUngrouped = triggers.some(
    (trigger) => !trigger.groupId || !groupById.has(trigger.groupId),
  );
  if (hasUngrouped) {
    series.push({ key: UNGROUPED_KEY, label: ungroupedLabel, color: ungroupedColor });
  }

  const slots = buildHourSlots(nowMs, 24);
  const indexBySlot = new Map(slots.map((slot, index) => [slot, index]));

  const data: DashboardDatum[] = slots.map((slot) => {
    const datum: DashboardDatum = { label: hourLabel(slot) };
    for (const entry of series) datum[entry.key] = 0;
    return datum;
  });

  for (const trigger of triggers) {
    const key = trigger.groupId && groupById.has(trigger.groupId) ? trigger.groupId : UNGROUPED_KEY;
    for (const bucket of trigger.buckets) {
      const index = indexBySlot.get(hourSlotMs(new Date(bucket.time).getTime()));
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
    count24h: count24h(trigger),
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
      color: group.color,
      icon: group.icon,
      count24h: groupTriggers.reduce((sum, trigger) => sum + count24h(trigger), 0),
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
      count24h: ungrouped.reduce((sum, trigger) => sum + count24h(trigger), 0),
      totalEvents: ungrouped.reduce((sum, trigger) => sum + trigger.totalEvents, 0),
      triggers: ungrouped.map(toTriggerRow),
    });
  }

  return rows;
}
