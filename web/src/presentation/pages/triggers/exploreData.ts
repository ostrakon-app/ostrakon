import { TriggerEvent } from '@/domain/entities/Event';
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
const COUNTRY_METADATA_KEY = '_geo_country';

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

/** Visualizations offered for a dimension; the map only fits `@country` without a Y breakdown. */
export const visualizationsFor = (
  dimension: string,
  cross: string | null,
): ExploreVisualization[] => {
  if (cross) return CROSS_VISUALIZATIONS;
  return dimension === COUNTRY_DIMENSION ? COUNTRY_VISUALIZATIONS : BASE_VISUALIZATIONS;
};

/** First proposed visualization, selected when the dimension or breakdown changes. */
export const defaultVisualization = (
  dimension: string,
  cross: string | null,
): ExploreVisualization => visualizationsFor(dimension, cross)[0];

/** i18n key (triggers namespace) of a dimension label, or null for a raw metadata key. */
export const dimensionLabelKey = (dimension: string): string | null => {
  if (dimension === 'hour' || dimension === 'weekday') return `explore.dimensions.${dimension}`;
  if (dimension === COUNTRY_DIMENSION) return 'explore.dimensions.country';
  return null;
};

/** Resolve the grouping key of one event for a builtin or metadata dimension. */
export const dimensionValue = (
  event: TriggerEvent,
  dimension: string,
  labels: ExploreLabels = DEFAULT_LABELS,
): string | null => {
  if (dimension === 'hour') {
    return labels.hour(new Date(event.time).getHours());
  }
  if (dimension === 'weekday') {
    return labels.weekdays[(new Date(event.time).getDay() + 6) % 7];
  }
  const value = event.metadata[dimension === COUNTRY_DIMENSION ? COUNTRY_METADATA_KEY : dimension];
  if (value === undefined || value === null || value === '') return null;
  if (dimension === COUNTRY_DIMENSION && labels.country) return labels.country(String(value));
  return String(value);
};

/** Count events per dimension value. Builtin time dimensions stay in natural
 * order; metadata dimensions are sorted by count, ties broken alphabetically. */
export const aggregateEvents = (
  events: TriggerEvent[],
  dimension: string,
  labels: ExploreLabels = DEFAULT_LABELS,
): ExploreBucket[] => {
  const counts = new Map<string, number>();
  for (const event of events) {
    const value = dimensionValue(event, dimension, labels);
    if (value === null) continue;
    counts.set(value, (counts.get(value) ?? 0) + 1);
  }

  const buckets = [...counts.entries()].map(([label, value]) => ({ label, value }));

  if (dimension === 'hour') {
    return buckets.sort((left, right) => left.label.localeCompare(right.label));
  }
  if (dimension === 'weekday') {
    return buckets.sort(
      (left, right) =>
        labels.weekdays.indexOf(left.label) - labels.weekdays.indexOf(right.label),
    );
  }
  return buckets.sort(
    (left, right) => right.value - left.value || left.label.localeCompare(right.label),
  );
};

/** Weekday x hour grid used by the punch card, Monday first, local time. */
export const buildPunchcardRows = (
  events: TriggerEvent[],
  labels: ExploreLabels = DEFAULT_LABELS,
): PunchRow[] => {
  const grid = labels.weekdays.map(() => new Array<number>(24).fill(0));
  for (const event of events) {
    const date = new Date(event.time);
    const day = (date.getDay() + 6) % 7;
    grid[day][date.getHours()] += 1;
  }

  return labels.weekdays.map((day, index) => ({
    day,
    cells: grid[index].map((value, hour) => ({
      value,
      label: `${day} ${labels.hour(hour)}: ${value}`,
    })),
  }));
};
