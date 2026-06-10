import { BucketResponse, StatsPoint } from '../../entities/Stats';
import { TriggerWithStats } from '../../entities/Trigger';
import {
  calculateGlobalStatsFromTriggers,
  calculateTotalFromBuckets,
  calculateTotalFromStats,
  formatBucketLabel,
} from '../statsModel';

const makeTrigger = (overrides: Partial<TriggerWithStats> = {}): TriggerWithStats => ({
  id: '1',
  name: 'Test',
  slug: 'test',
  color: '#3b82f6',
  tags: [],
  accountId: 'acc-1',
  createdAt: '2026-01-01',
  allowPublicEvents: false,
  eventMode: 'click',
  maxBatchSize: null,
  totalEvents: 100,
  groupId: null,
  count: 10,
  trend: [1, 2, 3],
  buckets: [],
  totalTriggers: '10',
  colorClass: 'text-blue-400',
  bgClass: 'bg-blue-500/20',
  strokeColor: '#60a5fa',
  icon: 'bolt',
  ...overrides,
});

describe('calculateGlobalStatsFromTriggers', () => {
  it('sums period and all-time totals', () => {
    const triggers = [
      makeTrigger({ count: 10, totalEvents: 100 }),
      makeTrigger({ count: 5, totalEvents: 200 }),
    ];
    const result = calculateGlobalStatsFromTriggers(triggers);
    expect(result.periodEvents).toBe(15);
    expect(result.totalEvents).toBe(300);
  });

  it('picks the most active trigger', () => {
    const triggers = [
      makeTrigger({ name: 'Low', totalEvents: 10 }),
      makeTrigger({ name: 'High', totalEvents: 500 }),
      makeTrigger({ name: 'Mid', totalEvents: 50 }),
    ];
    expect(calculateGlobalStatsFromTriggers(triggers).mostActive).toBe('High');
  });

  it('returns dash when empty', () => {
    expect(calculateGlobalStatsFromTriggers([]).mostActive).toBe('-');
  });

  it('handles undefined count/totalEvents', () => {
    const triggers = [makeTrigger({ count: undefined as unknown as number, totalEvents: undefined as unknown as number })];
    const result = calculateGlobalStatsFromTriggers(triggers);
    expect(result.periodEvents).toBe(0);
    expect(result.totalEvents).toBe(0);
  });

  it('handles single trigger', () => {
    const triggers = [makeTrigger({ name: 'Solo', count: 7, totalEvents: 70 })];
    const result = calculateGlobalStatsFromTriggers(triggers);
    expect(result.periodEvents).toBe(7);
    expect(result.totalEvents).toBe(70);
    expect(result.mostActive).toBe('Solo');
  });

  it('handles triggers with zero values', () => {
    const triggers = [
      makeTrigger({ name: 'Zero', count: 0, totalEvents: 0 }),
      makeTrigger({ name: 'NonZero', count: 5, totalEvents: 20 }),
    ];
    const result = calculateGlobalStatsFromTriggers(triggers);
    expect(result.periodEvents).toBe(5);
    expect(result.totalEvents).toBe(20);
    expect(result.mostActive).toBe('NonZero');
  });

  it('picks first trigger as most active when tied', () => {
    const triggers = [
      makeTrigger({ name: 'First', totalEvents: 100 }),
      makeTrigger({ name: 'Second', totalEvents: 100 }),
    ];
    const result = calculateGlobalStatsFromTriggers(triggers);
    // Sort is descending, so the first in the sorted array wins
    expect(result.mostActive).toBe('First');
  });
});

describe('calculateTotalFromBuckets', () => {
  it('sums bucket counts', () => {
    const buckets: BucketResponse[] = [
      { time: '2026-01-01', count: 5 },
      { time: '2026-01-02', count: 10 },
      { time: '2026-01-03', count: 3 },
    ];
    expect(calculateTotalFromBuckets(buckets)).toBe(18);
  });

  it('returns 0 for empty array', () => {
    expect(calculateTotalFromBuckets([])).toBe(0);
  });

  it('returns count for single bucket', () => {
    const buckets: BucketResponse[] = [{ time: '2026-01-01', count: 42 }];
    expect(calculateTotalFromBuckets(buckets)).toBe(42);
  });

  it('returns 0 when all bucket counts are zero', () => {
    const buckets: BucketResponse[] = [
      { time: '2026-01-01', count: 0 },
      { time: '2026-01-02', count: 0 },
    ];
    expect(calculateTotalFromBuckets(buckets)).toBe(0);
  });
});

describe('calculateTotalFromStats', () => {
  it('sums stats points', () => {
    const stats: StatsPoint[] = [
      { bucket: '2026-01-01', count: 5, total_value: 0 },
      { bucket: '2026-01-02', count: 7, total_value: 0 },
    ];
    expect(calculateTotalFromStats(stats)).toBe(12);
  });

  it('returns 0 for empty array', () => {
    expect(calculateTotalFromStats([])).toBe(0);
  });

  it('returns count for single stats point', () => {
    const stats: StatsPoint[] = [{ bucket: '2026-01-01', count: 33, total_value: 0 }];
    expect(calculateTotalFromStats(stats)).toBe(33);
  });

  it('ignores total_value field', () => {
    const stats: StatsPoint[] = [
      { bucket: '2026-01-01', count: 3, total_value: 100 },
      { bucket: '2026-01-02', count: 4, total_value: 200 },
    ];
    expect(calculateTotalFromStats(stats)).toBe(7);
  });
});

describe('formatBucketLabel', () => {
  const date = new Date('2026-06-15T14:30:00Z');
  const iso = date.toISOString();

  it('formats hour:minute for short ranges', () => {
    for (const range of ['1h', '6h', '12h']) {
      const label = formatBucketLabel(iso, range);
      expect(label).toMatch(/^\d{1,2}:\d{2}$/);
    }
  });

  it('formats hour:00 for 24h', () => {
    const label = formatBucketLabel(iso, '24h');
    expect(label).toMatch(/^\d{1,2}:00$/);
  });

  it('formats day/month for medium ranges', () => {
    for (const range of ['7d', '30d', '90d', 'custom']) {
      const label = formatBucketLabel(iso, range);
      expect(label).toMatch(/^\d{1,2}\/\d{1,2}$/);
    }
  });

  it('formats month+day for long ranges', () => {
    for (const range of ['6m', '1y']) {
      const label = formatBucketLabel(iso, range);
      expect(label).toMatch(/\w+ \d{1,2}/);
    }
  });

  it('falls back to day/month for unknown range', () => {
    const label = formatBucketLabel(iso, 'unknown');
    expect(label).toMatch(/^\d{1,2}\/\d{1,2}$/);
  });

  it('handles midnight time for short ranges', () => {
    const midnight = new Date('2026-01-01T00:00:00Z').toISOString();
    const label = formatBucketLabel(midnight, '1h');
    expect(label).toMatch(/^\d{1,2}:00$/);
  });

  it('handles midnight time for 24h range', () => {
    const midnight = new Date('2026-01-01T00:00:00Z').toISOString();
    const label = formatBucketLabel(midnight, '24h');
    expect(label).toMatch(/^\d{1,2}:00$/);
  });

  it('pads single-digit minutes for short ranges', () => {
    const date = new Date('2026-03-10T08:05:00Z').toISOString();
    const label = formatBucketLabel(date, '6h');
    expect(label).toContain(':05');
  });

  it('handles first day of month for medium range', () => {
    const date = new Date('2026-03-01T12:00:00Z').toISOString();
    const label = formatBucketLabel(date, '7d');
    expect(label).toMatch(/^\d{1,2}\/\d{1,2}$/);
  });

  it('handles year boundary for long range', () => {
    const date = new Date('2026-01-01T12:00:00Z').toISOString();
    const label = formatBucketLabel(date, '1y');
    expect(label).toMatch(/\w+ \d{1,2}/);
  });
});
