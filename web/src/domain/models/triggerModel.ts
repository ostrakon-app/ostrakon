import { AVAILABLE_COLORS } from '../../shared/constants/config';
import { BucketResponse } from '../entities/Stats';
import { Trigger, TriggerWithStats } from '../entities/Trigger';

export const mapColorToClasses = (color: string | null) => {
  if (!color) {
    return {
      color: 'text-chart-3',
      bg: 'bg-chart-3/20',
      stroke: 'var(--color-chart-3)',
    };
  }
  const found = AVAILABLE_COLORS.find(c => c.hex === color);
  if (found) {
    return {
      color: found.tailwind.text,
      bg: found.tailwind.bg,
      stroke: found.tailwind.stroke,
    };
  }
  // Default to blue
  return {
    color: 'text-chart-3',
    bg: 'bg-chart-3/20',
    stroke: 'var(--color-chart-3)',
  };
};

export const enrichTriggerWithStats = (
  trigger: Trigger,
  buckets: BucketResponse[]
): TriggerWithStats => {
  const styles = mapColorToClasses(trigger.color);
  const totalCount = buckets.reduce((acc, curr) => acc + curr.count, 0);
  const trend = buckets.map(b => b.count);

  return {
    ...trigger,
    count: totalCount,
    trend: trend.length > 0 ? trend : [0, 0, 0, 0, 0, 0, 0],
    buckets: buckets,
    totalTriggers: totalCount.toString(),
    colorClass: styles.color,
    bgClass: styles.bg,
    strokeColor: styles.stroke,
    icon: 'bolt',
  };
};

export const incrementTriggerCount = (trigger: TriggerWithStats): TriggerWithStats => {
  const updatedBuckets = trigger.buckets.length > 0
    ? [
        ...trigger.buckets.slice(0, -1),
        { ...trigger.buckets[trigger.buckets.length - 1], count: trigger.buckets[trigger.buckets.length - 1].count + 1 },
      ]
    : trigger.buckets;

  return {
    ...trigger,
    count: trigger.count + 1,
    totalEvents: trigger.totalEvents + 1,
    trend: trigger.trend.length > 0
      ? [...trigger.trend.slice(0, -1), (trigger.trend[trigger.trend.length - 1] || 0) + 1]
      : [1],
    buckets: updatedBuckets,
  };
};
