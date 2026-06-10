import { AVAILABLE_COLORS } from '../../shared/constants/config';
import { BucketResponse } from '../entities/Stats';
import { PublicTrigger, PublicTriggerWithStats } from '../entities/Trigger';

export const mapColorToClasses = (color: string | null) => {
  if (!color) {
    return {
      color: 'text-blue-400',
      bg: 'bg-blue-500/20',
      stroke: '#60a5fa',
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
    color: 'text-blue-400',
    bg: 'bg-blue-500/20',
    stroke: '#60a5fa',
  };
};

export const enrichPublicTriggerWithStats = (
  trigger: PublicTrigger,
  buckets: BucketResponse[]
): PublicTriggerWithStats => {
  const styles = mapColorToClasses(trigger.color);
  const totalCount = buckets.reduce((acc, curr) => acc + curr.count, 0);
  const trend = buckets.map(b => b.count);

  return {
    ...trigger,
    count: totalCount,
    trend: trend.length > 0 ? trend : [0, 0, 0, 0, 0, 0, 0],
    buckets: buckets,
    colorClass: styles.color,
    bgClass: styles.bg,
    strokeColor: styles.stroke,
  };
};
