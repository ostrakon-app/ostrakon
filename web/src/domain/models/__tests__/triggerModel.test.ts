import { BucketResponse } from '../../entities/Stats';
import { Trigger, TriggerWithStats } from '../../entities/Trigger';
import { mapColorToClasses, enrichTriggerWithStats, incrementTriggerCount } from '../triggerModel';

const baseTrigger: Trigger = {
  id: 'trigger-1',
  name: 'Read a book',
  slug: 'read-a-book',
  color: '#3b82f6',
  description: 'Track reading',
  tags: ['reading'],
  accountId: 'acc-1',
  createdAt: '2026-01-01',
  allowPublicEvents: false,
  eventMode: 'click',
  maxBatchSize: null,
  totalEvents: 42,
  groupId: null,
};

const buckets: BucketResponse[] = [
  { time: '2026-01-01T00:00:00Z', count: 3 },
  { time: '2026-01-01T01:00:00Z', count: 7 },
  { time: '2026-01-01T02:00:00Z', count: 5 },
];

describe('mapColorToClasses', () => {
  it('returns tailwind classes for known color', () => {
    const result = mapColorToClasses('#ef4444');
    expect(result.color).toBe('text-chart-1-text');
    expect(result.bg).toBe('bg-chart-1/10');
    expect(result.stroke).toBe('var(--color-chart-1)');
  });

  it('remaps an unknown colour to the nearest chart token', () => {
    const result = mapColorToClasses('#6366f1');
    expect(result.color).toBe('text-chart-3-text');
    expect(result.bg).toBe('bg-chart-3/10');
    expect(result.stroke).toBe('var(--color-chart-3)');
  });

  it('handles all available colors', () => {
    const knownHexes = ['#ef4444', '#3b82f6', '#22c55e', '#a855f7', '#f59e0b'];
    for (const hex of knownHexes) {
      const result = mapColorToClasses(hex);
      // Each known color should return its own specific classes, not undefined
      expect(result.color).toBeDefined();
      expect(result.bg).toBeDefined();
      expect(result.stroke).toBeDefined();
    }
  });

  it('returns default for empty string color', () => {
    const result = mapColorToClasses('');
    expect(result.color).toBe('text-chart-3-text');
    expect(result.bg).toBe('bg-chart-3/10');
    expect(result.stroke).toBe('var(--color-chart-3)');
  });

  it('returns default for null color', () => {
    const result = mapColorToClasses(null);
    expect(result.color).toBe('text-chart-3-text');
    expect(result.bg).toBe('bg-chart-3/10');
    expect(result.stroke).toBe('var(--color-chart-3)');
  });

  it('returns green classes for green hex', () => {
    const result = mapColorToClasses('#22c55e');
    expect(result.color).toBe('text-chart-6-text');
    expect(result.bg).toBe('bg-chart-6/10');
    expect(result.stroke).toBe('var(--color-chart-6)');
  });

  it('returns purple classes for purple hex', () => {
    const result = mapColorToClasses('#a855f7');
    expect(result.color).toBe('text-chart-4-text');
    expect(result.bg).toBe('bg-chart-4/10');
    expect(result.stroke).toBe('var(--color-chart-4)');
  });
});

describe('enrichTriggerWithStats', () => {
  it('computes count from buckets', () => {
    const result = enrichTriggerWithStats(baseTrigger, buckets);
    expect(result.count).toBe(15);
  });

  it('builds trend array from bucket counts', () => {
    const result = enrichTriggerWithStats(baseTrigger, buckets);
    expect(result.trend).toEqual([3, 7, 5]);
  });

  it('uses default trend when buckets empty', () => {
    const result = enrichTriggerWithStats(baseTrigger, []);
    expect(result.trend).toEqual([0, 0, 0, 0, 0, 0, 0]);
    expect(result.count).toBe(0);
  });

  it('preserves original trigger fields', () => {
    const result = enrichTriggerWithStats(baseTrigger, buckets);
    expect(result.id).toBe('trigger-1');
    expect(result.name).toBe('Read a book');
    expect(result.totalEvents).toBe(42);
  });

  it('maps color to style classes', () => {
    const result = enrichTriggerWithStats(baseTrigger, buckets);
    expect(result.colorClass).toBe('text-chart-3-text');
    expect(result.bgClass).toBe('bg-chart-3/10');
    expect(result.strokeColor).toBe('var(--color-chart-3)');
  });

  it('sets icon to bolt', () => {
    const result = enrichTriggerWithStats(baseTrigger, buckets);
    expect(result.icon).toBe('bolt');
  });

  it('sets totalTriggers as string of count', () => {
    const result = enrichTriggerWithStats(baseTrigger, buckets);
    expect(result.totalTriggers).toBe('15');
  });

  it('handles trigger without optional description', () => {
    const { description: _description, ...triggerNoDesc } = baseTrigger;
    const result = enrichTriggerWithStats(triggerNoDesc, buckets);
    expect(result.id).toBe('trigger-1');
    expect(result.count).toBe(15);
    expect(result.description).toBeUndefined();
  });

  it('handles single bucket', () => {
    const result = enrichTriggerWithStats(baseTrigger, [{ time: '2026-01-01', count: 7 }]);
    expect(result.count).toBe(7);
    expect(result.trend).toEqual([7]);
  });

  it('passes through buckets as-is', () => {
    const result = enrichTriggerWithStats(baseTrigger, buckets);
    expect(result.buckets).toEqual(buckets);
  });
});

describe('incrementTriggerCount', () => {
  const enriched = enrichTriggerWithStats(baseTrigger, buckets);

  it('increments count and totalEvents by 1', () => {
    const result = incrementTriggerCount(enriched);
    expect(result.count).toBe(enriched.count + 1);
    expect(result.totalEvents).toBe(enriched.totalEvents + 1);
  });

  it('increments last bucket count', () => {
    const result = incrementTriggerCount(enriched);
    const lastBucket = result.buckets[result.buckets.length - 1];
    expect(lastBucket.count).toBe(6); // was 5
  });

  it('increments last trend value', () => {
    const result = incrementTriggerCount(enriched);
    const lastTrend = result.trend[result.trend.length - 1];
    expect(lastTrend).toBe(6); // was 5
  });

  it('handles empty buckets gracefully', () => {
    const empty = enrichTriggerWithStats(baseTrigger, []);
    const result = incrementTriggerCount(empty);
    expect(result.count).toBe(1);
    expect(result.buckets).toEqual([]);
    // Default trend [0,0,0,0,0,0,0] with last incremented to 1
    expect(result.trend).toEqual([0, 0, 0, 0, 0, 0, 1]);
  });

  it('does not mutate the original trigger', () => {
    const before = JSON.parse(JSON.stringify(enriched));
    incrementTriggerCount(enriched);
    expect(enriched.count).toBe(before.count);
    expect(enriched.totalEvents).toBe(before.totalEvents);
    expect(enriched.trend).toEqual(before.trend);
    expect(enriched.buckets).toEqual(before.buckets);
  });

  it('handles trend with zero last element', () => {
    const trigger: TriggerWithStats = {
      ...enriched,
      trend: [5, 3, 0],
    };
    const result = incrementTriggerCount(trigger);
    expect(result.trend[result.trend.length - 1]).toBe(1);
  });

  it('only modifies last bucket, keeps others unchanged', () => {
    const result = incrementTriggerCount(enriched);
    expect(result.buckets[0].count).toBe(3);
    expect(result.buckets[1].count).toBe(7);
    expect(result.buckets[2].count).toBe(6);
  });

  it('handles multiple consecutive increments', () => {
    let result = incrementTriggerCount(enriched);
    result = incrementTriggerCount(result);
    result = incrementTriggerCount(result);
    expect(result.count).toBe(enriched.count + 3);
    expect(result.totalEvents).toBe(enriched.totalEvents + 3);
    expect(result.trend[result.trend.length - 1]).toBe(5 + 3);
  });
});
