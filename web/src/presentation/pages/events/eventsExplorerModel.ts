import { MetadataFieldType, TriggerEvent } from '@/domain/entities/Event';
import { BucketResponse, StatsResponse } from '@/domain/entities/Stats';
import { TimeRange } from '@/shared/constants/config';
import { CustomDateRange, calculateCustomInterval } from '@/shared/types/dateRange';

export const STATS_INTERVALS = [
  '1m',
  '5m',
  '15m',
  '30m',
  '1h',
  '6h',
  '12h',
  '1d',
  '7d',
  '30d',
] as const;

export type StatsInterval = (typeof STATS_INTERVALS)[number];

const INTERVAL_SECONDS: Record<StatsInterval, number> = {
  '1m': 60,
  '5m': 300,
  '15m': 900,
  '30m': 1800,
  '1h': 3600,
  '6h': 21600,
  '12h': 43200,
  '1d': 86400,
  '7d': 604800,
  '30d': 2592000,
};

// Smallest interval that keeps a range under ~200 buckets per trigger.
const MIN_INTERVAL_BY_RANGE: Record<Exclude<TimeRange, 'custom'>, StatsInterval> = {
  '1h': '1m',
  '6h': '5m',
  '12h': '15m',
  '24h': '30m',
  '7d': '1h',
  '30d': '6h',
  '90d': '1d',
  '6m': '1d',
  '1y': '7d',
};

/** Smallest safe stats interval for a range, mirroring `calculateCustomInterval`. */
export function minIntervalForRange(
  timeRange: TimeRange,
  customRange?: CustomDateRange | null,
): StatsInterval {
  if (timeRange === 'custom') {
    if (!customRange) return '1h';
    return calculateCustomInterval(customRange.from, customRange.to) as StatsInterval;
  }
  return MIN_INTERVAL_BY_RANGE[timeRange];
}

/** Intervals at or above the range minimum, so the bucket count stays bounded. */
export function allowedIntervals(minInterval: StatsInterval): StatsInterval[] {
  const minimum = INTERVAL_SECONDS[minInterval];
  return STATS_INTERVALS.filter((interval) => INTERVAL_SECONDS[interval] >= minimum);
}

/** Clamps a requested interval to the range minimum. */
export function resolveInterval(requested: string, minInterval: StatsInterval): StatsInterval {
  if (
    (STATS_INTERVALS as readonly string[]).includes(requested) &&
    INTERVAL_SECONDS[requested as StatsInterval] >= INTERVAL_SECONDS[minInterval]
  ) {
    return requested as StatsInterval;
  }
  return minInterval;
}

export interface MergedMetadataSchema {
  fields: Record<string, MetadataFieldType>;
  totalEventsAnalyzed: number;
}

export interface MergedStats {
  total: number;
  buckets: BucketResponse[];
}

export interface FacetValue {
  value: unknown;
  label: string;
  count: number;
}

/**
 * Merges the per-trigger metadata schemas into a single global schema.
 *
 * The backend only exposes the schema per trigger, so the explorer unions the
 * fields and sums the analyzed event counts. The first type seen for a key wins
 * to keep the sidebar stable while queries resolve.
 */
export function mergeMetadataSchemas(
  schemas: Array<
    { fields: Record<string, MetadataFieldType>; totalEventsAnalyzed: number } | undefined
  >,
): MergedMetadataSchema {
  const fields: Record<string, MetadataFieldType> = {};
  let totalEventsAnalyzed = 0;

  for (const schema of schemas) {
    if (!schema) continue;
    totalEventsAnalyzed += schema.totalEventsAnalyzed;
    for (const [key, type] of Object.entries(schema.fields)) {
      if (!(key in fields)) fields[key] = type;
    }
  }

  return { fields, totalEventsAnalyzed };
}

/** Merges per-trigger stats by summing buckets that share a timestamp. */
export function mergeStats(stats: Array<StatsResponse | undefined>): MergedStats {
  const buckets = new Map<string, number>();
  let total = 0;

  for (const entry of stats) {
    if (!entry) continue;
    total += entry.total;
    for (const bucket of entry.buckets) {
      buckets.set(bucket.time, (buckets.get(bucket.time) ?? 0) + bucket.count);
    }
  }

  return {
    total,
    buckets: [...buckets.entries()]
      .sort(([left], [right]) => new Date(left).getTime() - new Date(right).getTime())
      .map(([time, count]) => ({ time, count })),
  };
}

/** Counts the values of a metadata field across the loaded events. */
export function computeFieldFacets(events: TriggerEvent[], field: string, limit = 5): FacetValue[] {
  const counts = new Map<string, { value: unknown; count: number }>();

  for (const event of events) {
    if (!event.metadata || !(field in event.metadata)) continue;
    const value = event.metadata[field];
    // Facets are clickable filters, so only keep values the API can match
    // exactly (`metadata @> {key: value}`) with a primitive JSON value.
    if (value === null || value === undefined || typeof value === 'object') continue;
    const key = String(value);
    const existing = counts.get(key);
    if (existing) {
      existing.count += 1;
    } else {
      counts.set(key, { value, count: 1 });
    }
  }

  return [...counts.values()]
    .sort((left, right) => right.count - left.count)
    .slice(0, limit)
    .map((entry) => ({
      value: entry.value,
      label: entry.value == null ? 'null' : String(entry.value),
      count: entry.count,
    }));
}

/** Returns the min/max of a numeric metadata field, ignoring other types. */
export function computeNumericRange(
  events: TriggerEvent[],
  field: string,
): { min: number; max: number } | null {
  let min = Number.POSITIVE_INFINITY;
  let max = Number.NEGATIVE_INFINITY;
  let found = false;

  for (const event of events) {
    const value = event.metadata?.[field];
    if (typeof value !== 'number' || Number.isNaN(value)) continue;
    found = true;
    min = Math.min(min, value);
    max = Math.max(max, value);
  }

  return found ? { min, max } : null;
}

/** Sorts events newest first without mutating the input array. */
export function sortEventsByTimeDesc(events: TriggerEvent[]): TriggerEvent[] {
  return [...events].sort(
    (left, right) => new Date(right.time).getTime() - new Date(left.time).getTime(),
  );
}

/** Sorted union of every metadata key present in the loaded events. */
export function collectEventFields(events: TriggerEvent[]): string[] {
  const keys = new Set<string>();
  for (const event of events) {
    for (const key of Object.keys(event.metadata ?? {})) keys.add(key);
  }
  return [...keys].sort((left, right) => left.localeCompare(right));
}

/**
 * Picks the columns shown in the events table. The schema is authoritative
 * while it loads; loaded events are the fallback so the table never renders
 * empty columns.
 */
export function computeTableFields(
  schemaFields: string[],
  events: TriggerEvent[],
  max = 4,
): string[] {
  const fields = schemaFields.length > 0 ? schemaFields : collectEventFields(events);
  return fields.slice(0, max);
}

// Metadata is attacker-controlled (public ingestion), so neutralise spreadsheet
// formula injection before the CSV is opened in Excel/Sheets.
const FORMULA_INJECTION_PREFIX = /^[=+\-@\t\r]/;

function csvCell(value: string): string {
  const safe = FORMULA_INJECTION_PREFIX.test(value) ? `'${value}` : value;
  return `"${safe.replace(/"/g, '""')}"`;
}

function serializeCell(value: unknown): string {
  if (value == null) return '';
  if (typeof value === 'object') return JSON.stringify(value);
  return String(value);
}

/**
 * Builds a CSV from the rows already loaded in the browser.
 *
 * TODO(BEC-93): replace with the server-side CSV export endpoint once it lands.
 */
export function buildEventsCsv(
  events: TriggerEvent[],
  triggerNames: Record<string, string>,
): string {
  const fields = collectEventFields(events);
  const header = ['time', 'trigger_id', 'trigger_name', ...fields];
  const lines = [header.map(csvCell).join(',')];

  for (const event of events) {
    const row = [
      event.time,
      event.triggerId,
      triggerNames[event.triggerId] ?? '',
      ...fields.map((field) => serializeCell(event.metadata?.[field])),
    ];
    lines.push(row.map(csvCell).join(','));
  }

  return lines.join('\n');
}
