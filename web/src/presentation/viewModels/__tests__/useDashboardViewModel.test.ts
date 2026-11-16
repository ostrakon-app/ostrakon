import { act, renderHook } from '@testing-library/react';
import type { Group } from '@/domain/entities/Group';
import type { TriggerBatchEvent } from '@/domain/entities/SSEEvent';
import type { TriggerWithStats } from '@/domain/entities/Trigger';
import { useDashboardViewModel } from '../useDashboardViewModel';

const mocks = vi.hoisted(() => ({
  useTriggers: vi.fn(),
  useGroups: vi.fn(),
  useSSEAllEvents: vi.fn(),
  useBatchedTriggerEvent: vi.fn(),
}));

vi.mock('@/presentation/hooks/useTriggers', () => ({ useTriggers: mocks.useTriggers }));
vi.mock('@/presentation/hooks/useGroups', () => ({ useGroups: mocks.useGroups }));
vi.mock('@/presentation/hooks/useSSE', () => ({ useSSEAllEvents: mocks.useSSEAllEvents }));
vi.mock('@/presentation/hooks/useBatchedTriggerEvent', () => ({
  useBatchedTriggerEvent: mocks.useBatchedTriggerEvent,
}));

vi.mock('@/presentation/stores/sseStatusStore', () => ({
  useSSEStatusStore: (selector: (state: { eventTimestamps: number[] }) => unknown) =>
    selector({ eventTimestamps: [] }),
  computeEventsPerMinute: () => 0,
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, options?: Record<string, unknown>) =>
      options ? `${key}(${Object.values(options).join(',')})` : key,
    i18n: { language: 'en' },
  }),
}));

const group: Group = {
  id: 'g1',
  name: 'Homelab',
  color: '#22c55e',
  icon: 'server',
  ownerType: 'account',
  ownerId: 'account-1',
  triggerCount: 1,
  totalEvents: 10,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

const trigger: TriggerWithStats = {
  id: 't1',
  name: 'nas-cron',
  slug: null,
  color: null,
  tags: [],
  accountId: 'account-1',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'both',
  maxBatchSize: null,
  totalEvents: 10,
  groupId: 'g1',
  count: 4,
  trend: [4],
  buckets: [{ time: new Date().toISOString(), count: 4 }],
  totalTriggers: '4',
  colorClass: '',
  bgClass: '',
  strokeColor: '#60a5fa',
  icon: 'bolt',
};

const lastStatsParams = () => mocks.useTriggers.mock.calls.at(-1)?.[1];

describe('useDashboardViewModel chart window', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.useTriggers.mockReturnValue({
      data: [trigger],
      isLoading: false,
      error: null,
      refetch: vi.fn(),
    });
    mocks.useGroups.mockReturnValue({
      data: [group],
      isLoading: false,
      error: null,
      refetch: vi.fn(),
    });
    mocks.useBatchedTriggerEvent.mockReturnValue({ trigger: vi.fn() });
  });

  it('queries the 24h/hourly window by default', () => {
    const { result } = renderHook(() => useDashboardViewModel());

    expect(mocks.useTriggers).toHaveBeenCalledWith(undefined, {
      from: 'now-24h',
      interval: '1h',
    });
    expect(result.current.controls.timeRange).toBe('24h');
    expect(result.current.controls.interval).toBe('1h');
    expect(result.current.intervalUnit).toBe('hour');
  });

  it('shares one cache entry with the dashboard query at the default window', () => {
    renderHook(() => useDashboardViewModel());

    const params = mocks.useTriggers.mock.calls.map(([, stats]) => stats);
    expect(params).toHaveLength(2);
    expect(params[0]).toEqual(params[1]);
  });

  it('re-queries the chart stats when the range changes', () => {
    const { result } = renderHook(() => useDashboardViewModel());

    act(() => result.current.controls.setTimeRange('7d'));

    expect(result.current.controls.timeRange).toBe('7d');
    expect(result.current.controls.interval).toBe('1h');
    expect(lastStatsParams()).toEqual({ from: 'now-168h', interval: '1h' });
  });

  it('sends the custom window to the stats query', () => {
    const { result } = renderHook(() => useDashboardViewModel());

    act(() => result.current.controls.setTimeRange('custom'));
    act(() =>
      result.current.controls.setCustomRange({
        from: new Date('2026-11-01'),
        to: new Date('2026-11-05'),
      }),
    );

    const params = lastStatsParams() as { from: string; to: string; interval: string };
    expect(params).toHaveProperty('to');
    expect(params.interval).toBe('6h');
    expect(result.current.chartWindowLabel).toContain('chart.customWindow');
    expect(result.current.chartWindowLabel).not.toContain('2026-11-01');
  });

  it('renders a human window label instead of raw API params', () => {
    const { result } = renderHook(() => useDashboardViewModel());

    expect(result.current.chartWindowLabel).toContain('chart.rangeLabels.24h');
    expect(result.current.chartWindowLabel).not.toContain('now-24h');
  });

  it('never plots another window while the chart query is in flight', () => {
    const { result } = renderHook(() => useDashboardViewModel());
    expect(result.current.chart.series).toHaveLength(1);

    mocks.useTriggers.mockImplementation((_tags: unknown, stats: { from?: string }) =>
      stats?.from === 'now-168h'
        ? { data: undefined, isLoading: true, error: null, refetch: vi.fn() }
        : { data: [trigger], isLoading: false, error: null, refetch: vi.fn() },
    );

    act(() => result.current.controls.setTimeRange('7d'));

    expect(result.current.isChartLoading).toBe(true);
    expect(result.current.chart.data).toEqual([]);
    // The legend does not depend on the window, so it stays visible.
    expect(result.current.chart.series).toHaveLength(1);
  });

  it('surfaces a chart query error', () => {
    const error = new Error('boom');
    mocks.useTriggers.mockImplementation((_tags: unknown, stats: { from?: string }) =>
      stats?.from === 'now-168h'
        ? { data: undefined, isLoading: false, error, refetch: vi.fn() }
        : { data: [trigger], isLoading: false, error: null, refetch: vi.fn() },
    );

    const { result } = renderHook(() => useDashboardViewModel());
    act(() => result.current.controls.setTimeRange('7d'));

    expect(result.current.chartError).toBe(error);
  });

  it('flags a stats failure and surfaces it as the chart error', () => {
    mocks.useTriggers.mockReturnValue({
      data: [{ ...trigger, statsUnavailable: true, statsFailed: true }],
      isLoading: false,
      error: null,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useDashboardViewModel());

    expect(result.current.statsError).toBe(true);
    expect(result.current.statsPartial).toBe(false);
    expect(result.current.chartError).toBeInstanceOf(Error);
    expect(result.current.error).toBeNull();
    expect(result.current.kpis.eventsToday).toBeNull();
  });

  it('flags partial stats without an error when a trigger has no entry', () => {
    mocks.useTriggers.mockReturnValue({
      data: [trigger, { ...trigger, id: 't2', statsUnavailable: true }],
      isLoading: false,
      error: null,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useDashboardViewModel());

    expect(result.current.statsError).toBe(false);
    expect(result.current.statsPartial).toBe(true);
  });

  it('clamps the interval to the range minimum', () => {
    const { result } = renderHook(() => useDashboardViewModel());

    act(() => result.current.controls.setTimeRange('1y'));
    act(() => result.current.controls.setInterval('1h'));

    expect(result.current.controls.interval).toBe('7d');
    expect(lastStatsParams()).toEqual({ from: 'now-8760h', interval: '7d' });
  });

  it('keeps the chart type selection', () => {
    const { result } = renderHook(() => useDashboardViewModel());

    act(() => result.current.controls.setChartType('line'));

    expect(result.current.controls.chartType).toBe('line');
  });
});

describe('useDashboardViewModel live stream', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.useTriggers.mockReturnValue({
      data: [trigger],
      isLoading: false,
      error: null,
      refetch: vi.fn(),
    });
    mocks.useGroups.mockReturnValue({
      data: [group],
      isLoading: false,
      error: null,
      refetch: vi.fn(),
    });
    mocks.useBatchedTriggerEvent.mockReturnValue({ trigger: vi.fn() });
  });

  it('feeds the stream and the LAST timestamp from SSE batch events', () => {
    const { result } = renderHook(() => useDashboardViewModel());

    const options = mocks.useSSEAllEvents.mock.calls.at(-1)?.[0] as {
      onBatchEvent?: (event: TriggerBatchEvent) => void;
    };
    expect(options.onBatchEvent).toBeTypeOf('function');

    act(() =>
      options.onBatchEvent?.({
        id: 'batch-1',
        triggerId: 't1',
        eventCount: 2,
        eventTime: '2026-11-15T13:31:00Z',
        source: { type: 'authenticated', accountId: 'account-1', authType: 'jwt' },
      }),
    );

    expect(result.current.feed).toHaveLength(1);
    expect(result.current.feed[0]).toMatchObject({
      triggerId: 't1',
      eventTime: '2026-11-15T13:31:00Z',
    });
    // Beats the hourly bucket fallback, so the table shows "now" instead of "25m".
    expect(result.current.groupRows[0].triggers[0].lastEventAt).toBe('2026-11-15T13:31:00Z');
  });

  it('only advances the LAST timestamp for a newer event', () => {
    const { result } = renderHook(() => useDashboardViewModel());

    const options = mocks.useSSEAllEvents.mock.calls.at(-1)?.[0] as {
      onBatchEvent?: (event: TriggerBatchEvent) => void;
    };

    act(() =>
      options.onBatchEvent?.({
        id: 'batch-new',
        triggerId: 't1',
        eventCount: 1,
        eventTime: '2026-11-15T13:31:00Z',
        source: { type: 'authenticated', accountId: 'account-1', authType: 'jwt' },
      }),
    );
    act(() =>
      options.onBatchEvent?.({
        id: 'batch-old',
        triggerId: 't1',
        eventCount: 1,
        eventTime: '2026-11-15T13:30:00Z',
        source: { type: 'authenticated', accountId: 'account-1', authType: 'jwt' },
      }),
    );

    // The older batch must not drag the table label backwards.
    expect(result.current.groupRows[0].triggers[0].lastEventAt).toBe('2026-11-15T13:31:00Z');
  });

  it('compares RFC3339Nano timestamps in epoch, not as strings', () => {
    const { result } = renderHook(() => useDashboardViewModel());

    const options = mocks.useSSEAllEvents.mock.calls.at(-1)?.[0] as {
      onBatchEvent?: (event: TriggerBatchEvent) => void;
    };

    // `.900Z` is 900ms after the whole-second instant, but the bare "...00Z"
    // sorts *after* "...00.900Z" lexicographically ('Z' > '.'). The newer
    // instant must win, otherwise the table label jumps backwards.
    act(() =>
      options.onBatchEvent?.({
        id: 'batch-frac',
        triggerId: 't1',
        eventCount: 1,
        eventTime: '2026-11-15T13:31:00.900Z',
        source: { type: 'authenticated', accountId: 'account-1', authType: 'jwt' },
      }),
    );
    act(() =>
      options.onBatchEvent?.({
        id: 'batch-whole',
        triggerId: 't1',
        eventCount: 1,
        eventTime: '2026-11-15T13:31:00Z',
        source: { type: 'authenticated', accountId: 'account-1', authType: 'jwt' },
      }),
    );

    expect(result.current.groupRows[0].triggers[0].lastEventAt).toBe('2026-11-15T13:31:00.900Z');
  });

  it('keeps one feed entry per batch of a mixed flush', () => {
    const { result } = renderHook(() => useDashboardViewModel());

    const options = mocks.useSSEAllEvents.mock.calls.at(-1)?.[0] as {
      onBatchEvent?: (event: TriggerBatchEvent) => void;
    };

    // A mixed flush is split by source into two batch messages. The feed is a
    // live activity log, so each distinct batch surfaces exactly once; the own
    // batch is already counted client-side, but that counting lives in the SSE
    // cache update, not in the feed.
    act(() =>
      options.onBatchEvent?.({
        id: 'batch-public',
        triggerId: 't1',
        eventCount: 1,
        eventTime: '2026-11-15T13:31:00Z',
        source: { type: 'public', accountId: '' },
      }),
    );
    act(() =>
      options.onBatchEvent?.({
        id: 'batch-own',
        triggerId: 't1',
        eventCount: 1,
        eventTime: '2026-11-15T13:30:00Z',
        source: { type: 'authenticated', accountId: 'account-1', authType: 'jwt' },
      }),
    );

    expect(result.current.feed).toHaveLength(2);
    expect(result.current.feed[0].triggerId).toBe('t1');
    expect(result.current.feed[1].triggerId).toBe('t1');
    expect(result.current.groupRows[0].triggers[0].lastEventAt).toBe('2026-11-15T13:31:00Z');
  });
});
