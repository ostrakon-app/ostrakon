import { Group } from '../../entities/Group';
import { TriggerWithStats } from '../../entities/Trigger';
import {
  buildGroupedRows,
  buildHourlyChart,
  buildSparkline,
  computeDashboardKpis,
  hourLabel,
} from '../dashboardModel';

const baseTrigger: TriggerWithStats = {
  id: 't1',
  name: 'Trigger 1',
  slug: null,
  color: null,
  tags: [],
  accountId: 'account-1',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'both',
  maxBatchSize: null,
  totalEvents: 100,
  groupId: null,
  count: 0,
  trend: [],
  buckets: [],
  totalTriggers: '0',
  colorClass: '',
  bgClass: '',
  strokeColor: '#60a5fa',
  icon: 'bolt',
};

const groupA: Group = {
  id: 'g1',
  name: 'Alpha',
  color: '#ef4444',
  icon: 'folder',
  ownerType: 'account',
  ownerId: 'account-1',
  triggerCount: 1,
  totalEvents: 50,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

// A fixed "now" at a clean hour boundary, built in local time so slot math
// and labels are deterministic regardless of the machine timezone.
function localDate(hour: number): Date {
  return new Date(2026, 10, 15, hour, 0, 0, 0);
}

const NOW = localDate(14);

function bucketAt(hourOffsetFromNow: number, count: number) {
  const time = localDate(14 + hourOffsetFromNow);
  return { time: time.toISOString(), count };
}

describe('buildSparkline', () => {
  it('zero-fills missing hours', () => {
    const spark = buildSparkline([bucketAt(-1, 2), bucketAt(-3, 5)], NOW.getTime(), 4);
    // Hours: -3h=5, -2h=0, -1h=2, now=0
    expect(spark).toEqual([5, 0, 2, 0]);
  });
});

describe('hourLabel', () => {
  it('formats the hour as HH:00', () => {
    expect(hourLabel(NOW.getTime())).toBe('14:00');
  });
});

describe('computeDashboardKpis', () => {
  it('sums today counts and finds the busiest trigger', () => {
    const triggers = [
      { ...baseTrigger, id: 't1', name: 'A', count: 3 },
      { ...baseTrigger, id: 't2', name: 'B', count: 7 },
      { ...baseTrigger, id: 't3', name: 'C', count: 0 },
    ];

    const kpis = computeDashboardKpis(triggers);
    expect(kpis.eventsToday).toBe(10);
    expect(kpis.activeTriggers).toBe(2);
    expect(kpis.busiestToday).toBe('B');
  });

  it('returns null busiest when nothing fired today', () => {
    const kpis = computeDashboardKpis([{ ...baseTrigger, count: 0 }]);
    expect(kpis.busiestToday).toBeNull();
  });
});

describe('buildHourlyChart', () => {
  it('stacks counts per group across 24 hourly slots', () => {
    const triggerA: TriggerWithStats = {
      ...baseTrigger,
      id: 'ta',
      name: 'A',
      groupId: 'g1',
      buckets: [bucketAt(-1, 2), bucketAt(-2, 3)],
    };
    const triggerU: TriggerWithStats = {
      ...baseTrigger,
      id: 'tu',
      name: 'U',
      groupId: null,
      buckets: [bucketAt(-1, 5)],
    };

    const { data, series } = buildHourlyChart(
      [triggerA, triggerU],
      [groupA],
      NOW.getTime(),
      'Ungrouped',
      'var(--color-primary)',
    );

    expect(series.map((s) => s.label)).toEqual(['Alpha', 'Ungrouped']);
    expect(series[0].color).toBe('#ef4444');
    expect(series[1].color).toBe('var(--color-primary)');
    expect(data).toHaveLength(24);

    const last = data[23]; // now slot
    const previous = data[22]; // -1h slot
    expect(previous[groupA.id]).toBe(2);
    expect(previous.__ungrouped__).toBe(5);
    expect(previous.label).toBe('13:00');
    expect(last.label).toBe('14:00');
  });
});

describe('buildGroupedRows', () => {
  it('groups triggers by group and falls back to an ungrouped bucket', () => {
    const inGroup: TriggerWithStats = {
      ...baseTrigger,
      id: 'ta',
      name: 'A',
      groupId: 'g1',
      count: 4,
      buckets: [bucketAt(-1, 4)],
    };
    const ungrouped: TriggerWithStats = {
      ...baseTrigger,
      id: 'tu',
      name: 'U',
      groupId: null,
      count: 9,
      buckets: [bucketAt(-1, 9)],
    };

    const rows = buildGroupedRows(
      [inGroup, ungrouped],
      [groupA],
      { ta: '2026-11-15T13:30:00Z' },
      NOW.getTime(),
      'Ungrouped',
      'var(--color-primary)',
    );

    expect(rows).toHaveLength(2);
    expect(rows[0].label).toBe('Alpha');
    expect(rows[0].triggers).toHaveLength(1);
    expect(rows[0].triggers[0].count24h).toBe(4);
    // SSE timestamp wins over the bucket fallback.
    expect(rows[0].triggers[0].lastEventAt).toBe('2026-11-15T13:30:00Z');
    expect(rows[1].label).toBe('Ungrouped');
    expect(rows[1].group).toBeNull();
    // No SSE timestamp: falls back to the last non-empty hourly bucket.
    expect(rows[1].triggers[0].lastEventAt).toBe(bucketAt(-1, 9).time);
  });

  it('leaves lastEventAt null for an idle trigger with no buckets', () => {
    const idle: TriggerWithStats = { ...baseTrigger, id: 'idle', count: 0, buckets: [] };

    const rows = buildGroupedRows(
      [idle],
      [],
      {},
      NOW.getTime(),
      'Ungrouped',
      'var(--color-primary)',
    );

    expect(rows[0].triggers[0].lastEventAt).toBeNull();
  });
});
