import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import { MetadataSchemaResponse } from '@/domain/entities/Event';
import { Trigger } from '@/domain/entities/Trigger';
import { eventRepository, triggerRepository } from '@/infrastructure/repositories';
import { useEventsExplorer } from '../useEventsExplorer';

vi.mock('@/infrastructure/repositories', () => ({
  triggerRepository: {
    getAll: vi.fn(),
  },
  eventRepository: {
    getEvents: vi.fn(),
    getStats: vi.fn(),
    getMetadataSchema: vi.fn(),
  },
  apiKeyRepository: {},
  authRepository: {},
  publicTriggerRepository: {},
}));

const createWrapper = () => {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
};

const trigger = (id: string, name: string): Trigger => ({
  id,
  name,
  slug: id,
  color: null,
  tags: [],
  accountId: 'account-1',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'both',
  maxBatchSize: null,
  totalEvents: 0,
  groupId: null,
});

const eventsResponse = (
  triggerId: string,
  time: string,
  nextCursor: string | null,
  hasMore: boolean,
) => ({
  triggerId,
  events: [{ time, triggerId, metadata: { source: 'cron' } }],
  nextCursor,
  hasMore,
});

describe('useEventsExplorer', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(triggerRepository.getAll).mockResolvedValue([
      trigger('t1', 'First'),
      trigger('t2', 'Second'),
    ]);
    vi.mocked(eventRepository.getMetadataSchema).mockImplementation(
      async (triggerId): Promise<MetadataSchemaResponse> =>
        triggerId === 't1'
          ? { triggerId, fields: { source: 'string', count: 'number' }, totalEventsAnalyzed: 10 }
          : { triggerId, fields: { source: 'string', flag: 'boolean' }, totalEventsAnalyzed: 5 },
    );
    vi.mocked(eventRepository.getStats).mockImplementation(async (triggerId) => ({
      triggerId,
      total: 1,
      from: 'from',
      to: 'to',
      buckets: [{ time: '2026-01-01T00:00:00Z', count: 1 }],
    }));
  });

  it('fans out one page per trigger, merges the results and advances every cursor', async () => {
    vi.mocked(eventRepository.getEvents).mockImplementation(async (triggerId, params) => {
      if (triggerId === 't1') {
        return params?.cursor
          ? eventsResponse('t1', '2026-01-01T09:00:00Z', null, false)
          : eventsResponse('t1', '2026-01-01T10:00:00Z', 'cursor-t1', true);
      }
      return eventsResponse('t2', '2026-01-01T11:00:00Z', null, false);
    });

    const { result } = renderHook(() => useEventsExplorer({ timeRange: '24h', interval: '1h' }), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.events).toHaveLength(2));
    expect(result.current.events.map((event) => event.time)).toEqual([
      '2026-01-01T11:00:00Z',
      '2026-01-01T10:00:00Z',
    ]);
    expect(result.current.hasMore).toBe(true);
    expect(result.current.nextCursor).toBe('cursor-t1');

    await waitFor(() => expect(result.current.schema.totalEventsAnalyzed).toBe(15));
    expect(result.current.schema.fields).toEqual({
      source: 'string',
      count: 'number',
      flag: 'boolean',
    });
    expect(result.current.stats.total).toBe(2);
    expect(result.current.stats.buckets).toEqual([{ time: '2026-01-01T00:00:00Z', count: 2 }]);

    act(() => result.current.loadMore());

    await waitFor(() => expect(result.current.events).toHaveLength(3));
    expect(result.current.events.map((event) => event.time)).toEqual([
      '2026-01-01T11:00:00Z',
      '2026-01-01T10:00:00Z',
      '2026-01-01T09:00:00Z',
    ]);
    expect(result.current.hasMore).toBe(false);
    expect(eventRepository.getEvents).toHaveBeenCalledWith(
      't1',
      expect.objectContaining({ cursor: 'cursor-t1' }),
    );
    // t2 had no cursor, so it must not be re-fetched on the second page.
    expect(
      vi.mocked(eventRepository.getEvents).mock.calls.filter(([id]) => id === 't2'),
    ).toHaveLength(1);
  });

  it('does not re-fetch a trigger that reports has_more without a cursor', async () => {
    vi.mocked(eventRepository.getEvents).mockImplementation(async (triggerId, params) => {
      if (triggerId === 't1') {
        // Inconsistent backend response: has_more true but no next_cursor.
        return eventsResponse('t1', '2026-01-01T10:00:00Z', null, true);
      }
      return params?.cursor
        ? eventsResponse('t2', '2026-01-01T09:00:00Z', null, false)
        : eventsResponse('t2', '2026-01-01T11:00:00Z', 'cursor-t2', true);
    });

    const { result } = renderHook(() => useEventsExplorer({ timeRange: '24h', interval: '1h' }), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.events).toHaveLength(2));
    expect(result.current.hasMore).toBe(true);
    expect(result.current.nextCursor).toBe('cursor-t2');

    act(() => result.current.loadMore());

    await waitFor(() => expect(result.current.events).toHaveLength(3));
    expect(
      vi.mocked(eventRepository.getEvents).mock.calls.filter(([id]) => id === 't1'),
    ).toHaveLength(1);
    expect(eventRepository.getEvents).toHaveBeenCalledWith(
      't2',
      expect.objectContaining({ cursor: 'cursor-t2' }),
    );
  });

  it('keeps the other triggers when one fan-out request fails', async () => {
    vi.mocked(eventRepository.getEvents).mockImplementation(async (triggerId) => {
      if (triggerId === 't1') throw new Error('forbidden');
      return eventsResponse('t2', '2026-01-01T11:00:00Z', null, false);
    });

    const { result } = renderHook(() => useEventsExplorer({ timeRange: '24h', interval: '1h' }), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.events).toHaveLength(1));
    expect(result.current.events[0].triggerId).toBe('t2');
    expect(result.current.failedTriggerIds).toEqual(['t1']);
    expect(result.current.eventsError).toBeNull();
    expect(result.current.hasMore).toBe(false);
  });

  it('clamps the stats interval to the range minimum', async () => {
    vi.mocked(eventRepository.getEvents).mockResolvedValue(
      eventsResponse('t1', '2026-01-01T10:00:00Z', null, false),
    );

    renderHook(() => useEventsExplorer({ timeRange: '1y', interval: '1m' }), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(eventRepository.getStats).toHaveBeenCalled());
    expect(eventRepository.getStats).toHaveBeenCalledWith(
      't1',
      expect.objectContaining({ interval: '7d' }),
    );
  });

  it('scopes the fan-out to a single trigger', async () => {
    vi.mocked(eventRepository.getEvents).mockResolvedValue(
      eventsResponse('t2', '2026-01-01T11:00:00Z', null, false),
    );

    const { result } = renderHook(
      () => useEventsExplorer({ timeRange: '24h', interval: '1h', triggerId: 't2' }),
      { wrapper: createWrapper() },
    );

    await waitFor(() => expect(result.current.events).toHaveLength(1));
    expect(result.current.scopedTriggers.map((entry) => entry.id)).toEqual(['t2']);
    expect(eventRepository.getEvents).toHaveBeenCalledTimes(1);
    expect(eventRepository.getEvents).toHaveBeenCalledWith(
      't2',
      expect.objectContaining({ sort: 'desc' }),
    );
  });
});
