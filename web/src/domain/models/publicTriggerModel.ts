import { resolveChartColor } from '../../shared/utils/chartColor';
import { BucketResponse } from '../entities/Stats';
import { PublicTrigger, PublicTriggerWithStats } from '../entities/Trigger';

export const mapColorToClasses = (color: string | null) => {
  const resolved = resolveChartColor(color);
  return { color: resolved.textClass, bg: resolved.bgClass, stroke: resolved.cssVar };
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
