import { StatsPoint, GlobalStats, BucketResponse } from '../entities/Stats';
import { TriggerWithStats } from '../entities/Trigger';

export const calculateGlobalStatsFromTriggers = (triggers: TriggerWithStats[]): GlobalStats => {
  const periodTotal = triggers.reduce((acc, curr) => acc + (curr.count || 0), 0);
  const allTimeTotal = triggers.reduce((acc, curr) => acc + (curr.totalEvents || 0), 0);
  const sorted = [...triggers].sort((a, b) => (b.totalEvents || 0) - (a.totalEvents || 0));
  const mostActive = sorted[0]?.name || '-';

  return {
    periodEvents: periodTotal,
    totalEvents: allTimeTotal,
    mostActive,
  };
};

export const calculateTotalFromBuckets = (buckets: BucketResponse[]): number => {
  return buckets.reduce((acc, cur) => acc + cur.count, 0);
};

export const formatBucketLabel = (bucket: string, timeRange: string, locale?: string): string => {
  const date = new Date(bucket);

  switch (timeRange) {
    case '1h':
    case '6h':
    case '12h':
      return `${date.getHours()}:${date.getMinutes().toString().padStart(2, '0')}`;
    case '24h':
      return `${date.getHours()}:00`;
    case '7d':
    case '30d':
    case '90d':
    case 'custom':
      return `${date.getDate()}/${date.getMonth() + 1}`;
    case '6m':
    case '1y':
      return `${date.toLocaleString(locale ?? 'default', { month: 'short' })} ${date.getDate()}`;
    default:
      return `${date.getDate()}/${date.getMonth() + 1}`;
  }
};

export const calculateTotalFromStats = (stats: StatsPoint[]): number => {
  return stats.reduce((acc, cur) => acc + cur.count, 0);
};
