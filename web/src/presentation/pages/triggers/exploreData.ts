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
}

const DEFAULT_LABELS: ExploreLabels = {
  weekdays: WEEKDAYS,
  hour: (hour) => `${String(hour).padStart(2, '0')}h`,
};

export interface ExploreBucket {
  label: string;
  value: number;
}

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
  const value = event.metadata[dimension];
  if (value === undefined || value === null || value === '') return null;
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
