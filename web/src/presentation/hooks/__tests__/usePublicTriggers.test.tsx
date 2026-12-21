import { QueryClient, QueryClientProvider, InfiniteData } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import type { TriggerEventsResponse } from '@/domain/entities/Event';
import type { StatsResponse } from '@/domain/entities/Stats';
import type { PublicTrigger, PublicTriggerListResponse, PublicTriggerWithStats } from '@/domain/entities/Trigger';
import { publicTriggerRepository, systemRepository } from '@/infrastructure/repositories';
import type { PublicTriggersWithPagination } from '@/shared/useCases/publicTriggers';
import {
  useCreatePublicEvent,
  usePublicTrigger,
  usePublicTriggerEvents,
  usePublicTriggerPanes,
  usePublicTriggerStats,
  usePublicTriggers,
} from '../usePublicTriggers';

vi.mock('@/infrastructure/repositories', () => ({
  publicTriggerRepository: {
    getAll: vi.fn(),
    getById: vi.fn(),
    getStats: vi.fn(),
    getScopedStats: vi.fn(),
    getEvents: vi.fn(),
    getPanes: vi.fn(),
    createEvent: vi.fn(),
  },
  systemRepository: { getFeatures: vi.fn() },
}));

const createWrapper = () => {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
};

const eventsResponse: TriggerEventsResponse = {
  triggerId: 'trigger-1',
  events: [
    {
      time: '2026-01-01T00:00:00Z',
      triggerId: 'trigger-1',
      metadata: { host: 'sekai', _source_ip: '10.0.0.1' },
    },
  ],
  nextCursor: null,
  hasMore: false,
};

describe('usePublicTriggerEvents', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('fetches public events with the given params', async () => {
    vi.mocked(publicTriggerRepository.getEvents).mockResolvedValue(eventsResponse);

    const { result } = renderHook(
      () => usePublicTriggerEvents('trigger-1', { limit: 6, sort: 'desc' }),
      { wrapper: createWrapper() }
    );

    await waitFor(() => expect(result.current.isSuccess).toBe(true));

    expect(publicTriggerRepository.getEvents).toHaveBeenCalledWith('trigger-1', {
      limit: 6,
      sort: 'desc',
    });
    expect(result.current.data?.events).toHaveLength(1);
  });

  it('does not fetch without a trigger id', async () => {
    renderHook(() => usePublicTriggerEvents(''), { wrapper: createWrapper() });

    await waitFor(() => expect(publicTriggerRepository.getEvents).not.toHaveBeenCalled());
  });
});

describe('usePublicTriggers', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('skips the stats call and uses the payload total when stats are skipped', async () => {
    const list: PublicTriggerListResponse = {
      triggers: [
        {
          id: 'trigger-1',
          name: 'Global Clicker',
          color: null,
          tags: [],
          owner: 'Ostrakon',
          ownerType: 'system',
          allowPublicEvents: true,
          eventMode: 'both',
          maxBatchSize: null,
          totalEvents: 10,
        },
      ],
      total: 1,
      limit: 20,
      offset: 0,
    };
    vi.mocked(publicTriggerRepository.getAll).mockResolvedValue(list);

    const { result } = renderHook(
      () => usePublicTriggers({ skipStats: true }),
      { wrapper: createWrapper() }
    );

    await waitFor(() => expect(result.current.isSuccess).toBe(true));

    expect(publicTriggerRepository.getScopedStats).not.toHaveBeenCalled();
    expect(publicTriggerRepository.getStats).not.toHaveBeenCalled();
    expect(result.current.data?.pages[0].triggers[0].count).toBe(10);
  });
});

describe('useCreatePublicEvent', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(publicTriggerRepository.createEvent).mockResolvedValue(undefined);
  });

  const card = (totalEvents: number): PublicTriggerWithStats => ({
    id: 'trigger-1',
    name: 'Global Clicker',
    color: null,
    tags: [],
    owner: 'Ostrakon',
    ownerType: 'system',
    allowPublicEvents: true,
    eventMode: 'both',
    maxBatchSize: null,
    totalEvents,
    count: totalEvents,
    trend: [],
    buckets: [],
    colorClass: '',
    bgClass: '',
    strokeColor: '#60a5fa',
  });

  it('updates the list optimistically but leaves stats to the SSE stream', async () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    queryClient.setQueryData<InfiniteData<PublicTriggersWithPagination>>(['publicTriggers'], {
      pages: [{ triggers: [card(22)], total: 1, limit: 20, offset: 0, hasMore: false, statsError: false, statsTruncated: false }],
      pageParams: [0],
    });
    queryClient.setQueryData<StatsResponse>(['publicTriggerStats', 'trigger-1'], {
      triggerId: 'trigger-1',
      total: 22,
      from: 'now-24h',
      to: '',
      buckets: [],
    });

    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    const { result } = renderHook(() => useCreatePublicEvent(), { wrapper });

    await act(async () => {
      await result.current.mutateAsync({ triggerId: 'trigger-1' });
    });

    // The public stream cannot tell our own Fire from an anonymous one, so the
    // stats must not be bumped here: the SSE batch_event is the single increment.
    expect(queryClient.getQueryData<StatsResponse>(['publicTriggerStats', 'trigger-1'])?.total).toBe(22);

    const list = queryClient.getQueryData<InfiniteData<PublicTriggersWithPagination>>(['publicTriggers']);
    expect(list?.pages[0].triggers[0].totalEvents).toBe(23);
    expect(list?.pages[0].triggers[0].count).toBe(23);
  });

  it('invalidates the trigger payload and stats caches so a disconnected client refetches them', async () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );

    const trigger: PublicTrigger = {
      id: 'trigger-1',
      name: 'Global Clicker',
      color: null,
      tags: [],
      owner: 'Ostrakon',
      ownerType: 'system',
      allowPublicEvents: true,
      eventMode: 'both',
      maxBatchSize: null,
      totalEvents: 22,
    };
    const stats: StatsResponse = { triggerId: 'trigger-1', total: 22, from: 'now-24h', to: '', buckets: [] };

    vi.mocked(publicTriggerRepository.getById).mockResolvedValue(trigger);
    vi.mocked(publicTriggerRepository.getStats).mockResolvedValue(stats);

    // Activate both queries so the settle invalidation refetches them.
    renderHook(() => usePublicTrigger('trigger-1'), { wrapper });
    renderHook(() => usePublicTriggerStats('trigger-1'), { wrapper });
    await waitFor(() => expect(publicTriggerRepository.getById).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(publicTriggerRepository.getStats).toHaveBeenCalledTimes(1));

    const { result } = renderHook(() => useCreatePublicEvent(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ triggerId: 'trigger-1' });
    });

    await waitFor(() => expect(publicTriggerRepository.getById).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(publicTriggerRepository.getStats).toHaveBeenCalledTimes(2));
  });

  it('keeps the optimistic list increment after settle instead of refetching a pre-event total', async () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );

    const list: PublicTriggerListResponse = {
      triggers: [
        {
          id: 'trigger-1',
          name: 'Global Clicker',
          color: null,
          tags: [],
          owner: 'Ostrakon',
          ownerType: 'system',
          allowPublicEvents: true,
          eventMode: 'both',
          maxBatchSize: null,
          totalEvents: 22,
        },
      ],
      total: 1,
      limit: 20,
      offset: 0,
    };
    // The list endpoint reads the persisted count, and the ingest worker flushes
    // on a 1s buffer: a settle refetch would still see the pre-event total (22).
    vi.mocked(publicTriggerRepository.getAll).mockResolvedValue(list);

    // Mount the list so it is an active query: a settle invalidation would refetch it.
    renderHook(() => usePublicTriggers({ skipStats: true }), { wrapper });
    await waitFor(() => expect(publicTriggerRepository.getAll).toHaveBeenCalledTimes(1));

    const { result } = renderHook(() => useCreatePublicEvent(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ triggerId: 'trigger-1' });
      // Flush any settle-triggered refetch before asserting.
      await new Promise((resolve) => setTimeout(resolve, 0));
    });

    const [entry] = queryClient.getQueriesData<InfiniteData<PublicTriggersWithPagination>>({
      queryKey: ['publicTriggers'],
    });
    // The optimistic +1 must survive settle; refetching here would overwrite it
    // with the pre-event total because the ingest flush has not run yet.
    expect(entry?.[1]?.pages[0].triggers[0].totalEvents).toBe(23);
    expect(publicTriggerRepository.getAll).toHaveBeenCalledTimes(1);
  });
});

describe('usePublicTriggerPanes', () => {
  const features = (publicTriggers: boolean) => ({
    edition: 'community' as const,
    publicTriggers,
    signup: true,
  });

  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(publicTriggerRepository.getPanes).mockResolvedValue([]);
  });

  it('lists the public panes once the instance allows public triggers', async () => {
    vi.mocked(systemRepository.getFeatures).mockResolvedValue(features(true));

    const { result } = renderHook(() => usePublicTriggerPanes('trigger-1'), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.data).toEqual([]));
    expect(publicTriggerRepository.getPanes).toHaveBeenCalledWith('trigger-1');
  });

  it('calls nothing when the instance disables public triggers', async () => {
    vi.mocked(systemRepository.getFeatures).mockResolvedValue(features(false));
    const wrapper = createWrapper();

    renderHook(() => usePublicTriggerPanes('trigger-1'), { wrapper });
    await waitFor(() => expect(systemRepository.getFeatures).toHaveBeenCalled());
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });

    expect(publicTriggerRepository.getPanes).not.toHaveBeenCalled();
  });

  it('calls nothing while the instance switch is still unknown', () => {
    vi.mocked(systemRepository.getFeatures).mockReturnValue(new Promise(() => {}));

    renderHook(() => usePublicTriggerPanes('trigger-1'), { wrapper: createWrapper() });

    expect(publicTriggerRepository.getPanes).not.toHaveBeenCalled();
  });
});
