import { BucketResponse } from '../../entities/Stats';
import { PublicTrigger } from '../../entities/Trigger';
import { enrichPublicTriggerWithStats, mapColorToClasses } from '../publicTriggerModel';

const publicTrigger: PublicTrigger = {
  id: 'pub-1',
  name: 'Public Counter',
  color: '#22c55e',
  description: 'A public trigger',
  tags: ['analytics'],
  owner: 'Acme Corp',
  ownerType: 'tenant',
  allowPublicEvents: true,
  eventMode: 'both',
  maxBatchSize: 10,
  totalEvents: 1000,
};

const buckets: BucketResponse[] = [
  { time: '2026-01-01T00:00:00Z', count: 10 },
  { time: '2026-01-01T01:00:00Z', count: 20 },
];

describe('enrichPublicTriggerWithStats', () => {
  it('computes count from buckets', () => {
    const result = enrichPublicTriggerWithStats(publicTrigger, buckets);
    expect(result.count).toBe(30);
  });

  it('builds trend array', () => {
    const result = enrichPublicTriggerWithStats(publicTrigger, buckets);
    expect(result.trend).toEqual([10, 20]);
  });

  it('uses default trend when empty', () => {
    const result = enrichPublicTriggerWithStats(publicTrigger, []);
    expect(result.trend).toEqual([0, 0, 0, 0, 0, 0, 0]);
  });

  it('maps color to green classes', () => {
    const result = enrichPublicTriggerWithStats(publicTrigger, buckets);
    expect(result.colorClass).toBe('text-chart-6-text');
    expect(result.bgClass).toBe('bg-chart-6/10');
  });

  it('preserves original trigger fields', () => {
    const result = enrichPublicTriggerWithStats(publicTrigger, buckets);
    expect(result.id).toBe('pub-1');
    expect(result.allowPublicEvents).toBe(true);
    expect(result.totalEvents).toBe(1000);
  });

  it('handles single bucket', () => {
    const result = enrichPublicTriggerWithStats(publicTrigger, [{ time: '2026-01-01', count: 5 }]);
    expect(result.count).toBe(5);
    expect(result.trend).toEqual([5]);
  });

  it('handles zero-count buckets', () => {
    const zeroBuckets: BucketResponse[] = [
      { time: '2026-01-01', count: 0 },
      { time: '2026-01-02', count: 0 },
    ];
    const result = enrichPublicTriggerWithStats(publicTrigger, zeroBuckets);
    expect(result.count).toBe(0);
    expect(result.trend).toEqual([0, 0]);
  });

  it('handles trigger without optional description', () => {
    const { description: _description, ...triggerNoDesc } = publicTrigger;
    const result = enrichPublicTriggerWithStats(triggerNoDesc, buckets);
    expect(result.id).toBe('pub-1');
    expect(result.count).toBe(30);
    expect(result.description).toBeUndefined();
  });

  it('handles trigger with null maxBatchSize', () => {
    const trigger: PublicTrigger = {
      ...publicTrigger,
      maxBatchSize: null,
    };
    const result = enrichPublicTriggerWithStats(trigger, buckets);
    expect(result.maxBatchSize).toBeNull();
    expect(result.count).toBe(30);
  });

  it('passes through buckets as-is', () => {
    const result = enrichPublicTriggerWithStats(publicTrigger, buckets);
    expect(result.buckets).toEqual(buckets);
  });

  it('remaps an unknown colour to the nearest chart token', () => {
    const trigger: PublicTrigger = { ...publicTrigger, color: '#ff0000' };
    const result = enrichPublicTriggerWithStats(trigger, buckets);
    expect(result.colorClass).toBe('text-chart-1-text');
    expect(result.bgClass).toBe('bg-chart-1/10');
    expect(result.strokeColor).toBe('var(--color-chart-1)');
  });
});

describe('mapColorToClasses (public)', () => {
  it('falls back for unknown color', () => {
    const result = mapColorToClasses('#999999');
    expect(result.color).toBe('text-chart-3-text');
  });

  it('returns default for empty string color', () => {
    const result = mapColorToClasses('');
    expect(result.color).toBe('text-chart-3-text');
    expect(result.bg).toBe('bg-chart-3/10');
    expect(result.stroke).toBe('var(--color-chart-3)');
  });

  it('returns correct classes for red', () => {
    const result = mapColorToClasses('#ef4444');
    expect(result.color).toBe('text-chart-1-text');
    expect(result.bg).toBe('bg-chart-1/10');
    expect(result.stroke).toBe('var(--color-chart-1)');
  });

  it('returns correct classes for amber', () => {
    const result = mapColorToClasses('#f59e0b');
    expect(result.color).toBe('text-chart-2-text');
    expect(result.bg).toBe('bg-chart-2/10');
    expect(result.stroke).toBe('var(--color-chart-2)');
  });
});
