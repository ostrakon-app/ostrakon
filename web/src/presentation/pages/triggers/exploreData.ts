import type { BreakdownBucket, BreakdownPair } from '@/domain/entities/Event';
import type { PunchRow } from '@/presentation/components/ui/charts';

export const WEEKDAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'] as const;

export const BUILTIN_DIMENSIONS = ['hour', 'weekday'] as const;
export type BuiltinDimension = (typeof BUILTIN_DIMENSIONS)[number];

/** Localised labels for the builtin time dimensions. */
export interface ExploreLabels {
  /** Monday-first weekday labels. */
  weekdays: readonly string[];
  /** Format an hour of the day (0-23). */
  hour: (hour: number) => string;
  /** Display name of an ISO country code (`@country`); the raw code when absent. */
  country?: (code: string) => string;
}

const DEFAULT_LABELS: ExploreLabels = {
  weekdays: WEEKDAYS,
  hour: (hour) => `${String(hour).padStart(2, '0')}h`,
};

export interface ExploreBucket {
  label: string;
  value: number;
}

/** Server-derived dimension: the sender country, located from the IP (BEC-211). */
export const COUNTRY_DIMENSION = '@country';

export type ExploreVisualization =
  | 'map'
  | 'bars'
  | 'donut'
  | 'punch'
  | 'table'
  | 'line'
  | 'heatmap'
  | 'stack';

const BASE_VISUALIZATIONS: ExploreVisualization[] = ['bars', 'donut', 'punch', 'table', 'line'];
const COUNTRY_VISUALIZATIONS: ExploreVisualization[] = ['map', 'bars', 'line', 'donut', 'table'];
const CROSS_VISUALIZATIONS: ExploreVisualization[] = ['heatmap', 'stack'];

/**
 * Visualizations offered for a dimension; the map only fits `@country` without a Y
 * breakdown, and it counts events (the geo endpoint has no sum), so a sum drops it.
 */
export const visualizationsFor = (
  dimension: string,
  cross: string | null,
  summed = false,
): ExploreVisualization[] => {
  if (cross) return CROSS_VISUALIZATIONS;
  if (dimension !== COUNTRY_DIMENSION) return BASE_VISUALIZATIONS;
  return summed ? COUNTRY_VISUALIZATIONS.filter((viz) => viz !== 'map') : COUNTRY_VISUALIZATIONS;
};

/** First proposed visualization, selected when the dimension or breakdown changes. */
export const defaultVisualization = (
  dimension: string,
  cross: string | null,
  summed = false,
): ExploreVisualization => visualizationsFor(dimension, cross, summed)[0];

/** i18n key (triggers namespace) of a dimension label, or null for a raw metadata key. */
export const dimensionLabelKey = (dimension: string): string | null => {
  if (dimension === 'hour' || dimension === 'weekday') return `explore.dimensions.${dimension}`;
  if (dimension === COUNTRY_DIMENSION) return 'explore.dimensions.country';
  return null;
};

const isBuiltin = (dimension: string): boolean => dimension === 'hour' || dimension === 'weekday';

/** Display label of one server key: hours are 0-23, weekdays 1 (Monday) to 7. */
export const breakdownLabel = (
  dimension: string,
  key: string,
  labels: ExploreLabels = DEFAULT_LABELS,
): string => {
  if (dimension === 'hour') return labels.hour(Number(key));
  if (dimension === 'weekday') return labels.weekdays[Number(key) - 1] ?? key;
  if (dimension === COUNTRY_DIMENSION && labels.country) return labels.country(key);
  return key;
};

const bySize = (left: ExploreBucket, right: ExploreBucket): number =>
  right.value - left.value || left.label.localeCompare(right.label);

/** The figure of a bucket or a pair: the sum with `measure=sum:<key>`, the event count otherwise. */
const amountOf = (item: { count: number; value?: number }): number => item.value ?? item.count;

/** Server buckets as chart buckets. Builtin time dimensions stay in natural
 * order; metadata dimensions are sorted by figure (count or sum), ties broken alphabetically. */
export const bucketsFromBreakdown = (
  buckets: BreakdownBucket[],
  dimension: string,
  labels: ExploreLabels = DEFAULT_LABELS,
): ExploreBucket[] => {
  const mapped = buckets.map((bucket) => ({
    key: Number(bucket.key),
    label: breakdownLabel(dimension, bucket.key, labels),
    value: amountOf(bucket),
  }));
  if (isBuiltin(dimension)) {
    return mapped.sort((left, right) => left.key - right.key).map(({ label, value }) => ({ label, value }));
  }
  return mapped.map(({ label, value }) => ({ label, value })).sort(bySize);
};

/** Count of events for one pair of display labels. */
export const pairKey = (row: string, column: string): string => `${row}\u0000${column}`;

export interface BreakdownGrid {
  /** Values of the dimension, with the events they carry over every cross value. */
  dimension: ExploreBucket[];
  /** Values of the cross axis the server kept, with their events (the rest are in `otherByDimension`). */
  cross: ExploreBucket[];
  /** Per dimension label, the events whose cross value was beyond the server limit. */
  otherByDimension: Map<string, number>;
  /** Events per `pairKey(dimensionLabel, crossLabel)`. */
  counts: Map<string, number>;
}

/** Fold the pairs of a cross breakdown into the two axes the heatmap and the stack draw. */
export const gridFromBreakdown = (
  pairs: BreakdownPair[],
  dimension: string,
  cross: string,
  labels: ExploreLabels = DEFAULT_LABELS,
): BreakdownGrid => {
  const counts = new Map<string, number>();
  const dimensionTotals = new Map<string, number>();
  const crossTotals = new Map<string, number>();
  const otherByDimension = new Map<string, number>();
  const dimensionKeys = new Map<string, number>();
  const crossKeys = new Map<string, number>();

  for (const pair of pairs) {
    const amount = amountOf(pair);
    const row = breakdownLabel(dimension, pair.key, labels);
    dimensionTotals.set(row, (dimensionTotals.get(row) ?? 0) + amount);
    dimensionKeys.set(row, Number(pair.key));
    if (pair.crossKey === null) {
      otherByDimension.set(row, (otherByDimension.get(row) ?? 0) + amount);
      continue;
    }
    const column = breakdownLabel(cross, pair.crossKey, labels);
    crossKeys.set(column, Number(pair.crossKey));
    crossTotals.set(column, (crossTotals.get(column) ?? 0) + amount);
    counts.set(pairKey(row, column), amount);
  }

  const axis = (
    totals: Map<string, number>,
    keys: Map<string, number>,
    builtin: boolean,
  ): ExploreBucket[] => {
    const buckets = [...totals.entries()].map(([label, value]) => ({ label, value }));
    return builtin
      ? buckets.sort((left, right) => (keys.get(left.label) ?? 0) - (keys.get(right.label) ?? 0))
      : buckets.sort(bySize);
  };

  return {
    dimension: axis(dimensionTotals, dimensionKeys, isBuiltin(dimension)),
    cross: axis(crossTotals, crossKeys, isBuiltin(cross)),
    otherByDimension,
    counts,
  };
};

/** Weekday x hour grid used by the punch card, Monday first, from a `weekday` x `hour` breakdown. */
export const buildPunchcardRows = (
  pairs: BreakdownPair[],
  labels: ExploreLabels = DEFAULT_LABELS,
  formatValue: (value: number) => string = String,
): PunchRow[] => {
  const grid = labels.weekdays.map(() => new Array<number>(24).fill(0));
  for (const pair of pairs) {
    const day = Number(pair.key) - 1;
    const hour = Number(pair.crossKey);
    if (grid[day] && hour >= 0 && hour < 24) grid[day][hour] += amountOf(pair);
  }

  return labels.weekdays.map((day, index) => ({
    day,
    cells: grid[index].map((value, hour) => ({
      value,
      label: `${day} ${labels.hour(hour)}: ${formatValue(value)}`,
    })),
  }));
};
