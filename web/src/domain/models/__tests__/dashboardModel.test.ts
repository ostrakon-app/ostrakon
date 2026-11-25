import { Group } from '../../entities/Group';
import { TriggerWithStats } from '../../entities/Trigger';
import {
  buildChart,
  buildGroupedRows,
  buildSparkline,
  computeDashboardKpis,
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
    expect(kpis.busiestCount).toBe(7);
  });

  it('reports unknown KPIs instead of 0 when a trigger has no stats', () => {
    const kpis = computeDashboardKpis([
      { ...baseTrigger, count: 5 },
      { ...baseTrigger, id: 'unknown', count: 0, statsUnavailable: true },
    ]);

    expect(kpis.eventsToday).toBeNull();
    expect(kpis.activeTriggers).toBeNull();
    expect(kpis.busiestToday).toBeNull();
  });

  it('returns null busiest when nothing fired today', () => {
    const kpis = computeDashboardKpis([{ ...baseTrigger, count: 0 }]);
    expect(kpis.busiestToday).toBeNull();
    expect(kpis.busiestCount).toBe(0);
  });
});

describe('buildChart', () => {
  const HOUR = 3_600_000;
  // UTC-aligned so the axis math is timezone independent.
  const NOW_MS = Date.UTC(2026, 10, 15, 12, 0, 0);

  const bucketAtOffset = (offsetHours: number, count: number) => ({
    time: new Date(NOW_MS + offsetHours * HOUR).toISOString(),
    count,
  });

  const slotLabel = (ms: number) => new Date(ms).toISOString().slice(11, 16);

  const inGroup: TriggerWithStats = {
    ...baseTrigger,
    id: 'ta',
    name: 'A',
    groupId: 'g1',
    buckets: [bucketAtOffset(-1, 2), bucketAtOffset(-2, 3)],
  };
  const ungrouped: TriggerWithStats = {
    ...baseTrigger,
    id: 'tu',
    name: 'U',
    groupId: null,
    buckets: [bucketAtOffset(-1, 5)],
  };

  it('stacks counts per group and zero-fills the requested window', () => {
    const { data, series } = buildChart(
      [inGroup, ungrouped],
      [groupA],
      { fromMs: NOW_MS - 3 * HOUR, toMs: NOW_MS, intervalMs: HOUR },
      'Ungrouped',
      'var(--color-primary)',
      slotLabel,
    );

    expect(series.map((s) => s.label)).toEqual(['Alpha', 'Ungrouped']);
    expect(series[0].color).toBe('var(--color-chart-1)');
    expect(series[1].color).toBe('var(--color-primary)');
    // The bucket that contains `fromMs` is part of the window.
    expect(data.map((datum) => datum.label)).toEqual(['09:00', '10:00', '11:00', '12:00']);
    expect(data[0]).toMatchObject({ label: '09:00', g1: 0 });
    expect(data[1]).toMatchObject({ label: '10:00', g1: 3 });
    expect(data[2]).toMatchObject({ label: '11:00', g1: 2, __ungrouped__: 5 });
    expect(data[3]).toMatchObject({ label: '12:00', g1: 0, __ungrouped__: 0 });
  });

  it('keeps the axis width when the window starts off a bucket boundary', () => {
    const { data } = buildChart(
      [inGroup],
      [groupA],
      { fromMs: NOW_MS - 4.5 * HOUR, toMs: NOW_MS, intervalMs: HOUR },
      'Ungrouped',
      'var(--color-primary)',
      slotLabel,
    );

    expect(data.map((datum) => datum.label)).toEqual([
      '08:00',
      '09:00',
      '10:00',
      '11:00',
      '12:00',
    ]);
    expect(data[2].g1).toBe(3);
  });

  it('aggregates buckets into the selected interval', () => {
    const coarse: TriggerWithStats = {
      ...baseTrigger,
      id: 'tc',
      name: 'C',
      groupId: 'g1',
      buckets: [bucketAtOffset(-12, 2), bucketAtOffset(-6, 3)],
    };

    const { data } = buildChart(
      [coarse],
      [groupA],
      { fromMs: NOW_MS - 18 * HOUR, toMs: NOW_MS, intervalMs: 6 * HOUR },
      'Ungrouped',
      'var(--color-primary)',
      slotLabel,
    );

    expect(data.map((datum) => datum.label)).toEqual(['18:00', '00:00', '06:00', '12:00']);
    expect(data[0].g1).toBe(0);
    expect(data[1].g1).toBe(2);
    expect(data[2].g1).toBe(3);
    expect(data[3].g1).toBe(0);
  });

  it('keeps an empty axis when no bucket landed in the window', () => {
    const idle: TriggerWithStats = { ...baseTrigger, id: 'idle', groupId: 'g1', buckets: [] };

    const { data } = buildChart(
      [idle],
      [groupA],
      { fromMs: NOW_MS - 2 * HOUR, toMs: NOW_MS, intervalMs: HOUR },
      'Ungrouped',
      'var(--color-primary)',
      slotLabel,
    );

    expect(data).toHaveLength(3);
    expect(data.every((datum) => datum.g1 === 0)).toBe(true);
  });

  it('anchors an empty 7d axis on the backend origin, not the Unix epoch', () => {
    const DAY = 24 * HOUR;
    const idle: TriggerWithStats = { ...baseTrigger, id: 'idle', groupId: 'g1', buckets: [] };
    const dayLabel = (ms: number) => new Date(ms).toISOString().slice(0, 10);

    const { data } = buildChart(
      [idle],
      [groupA],
      { fromMs: Date.UTC(2026, 10, 1), toMs: Date.UTC(2026, 10, 30), intervalMs: 7 * DAY },
      'Ungrouped',
      'var(--color-primary)',
      dayLabel,
    );

    expect(data.length).toBeGreaterThan(0);
    // TimescaleDB starts 7d buckets on Mondays (origin 2000-01-03); the Unix
    // epoch would put them on Thursdays.
    for (const datum of data) {
      expect(new Date(`${datum.label}T00:00:00Z`).getUTCDay()).toBe(1);
    }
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

  it('gives a null 24h count to a trigger without stats and to its group', () => {
    const rows = buildGroupedRows(
      [
        { ...baseTrigger, id: 'ok', groupId: groupA.id, count: 3 },
        { ...baseTrigger, id: 'gone', groupId: groupA.id, count: 0, statsUnavailable: true },
      ],
      [groupA],
      {},
      NOW.getTime(),
      'Ungrouped',
      '#000',
    );

    expect(rows[0].count24h).toBeNull();
    expect(rows[0].triggers.map((row) => row.count24h)).toEqual([3, null]);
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
