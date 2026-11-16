import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import { ScopedEventsResponse, ScopedMetadataSchema } from '@/domain/entities/Event';
import { eventRepository } from '@/infrastructure/repositories';
import { useEventsExplorer } from '../useEventsExplorer';

vi.mock('@/infrastructure/repositories', () => ({
  eventRepository: {
    getScopedEvents: vi.fn(),
    getScopedMetadataSchema: vi.fn(),
  },
  apiKeyRepository: {},
  authRepository: {},
  triggerRepository: {},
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

const page = (
  events: Array<{ time: string; triggerId: string }>,
  nextCursor: string | null,
  extra: Partial<ScopedEventsResponse> = {},
): ScopedEventsResponse => ({
  events: events.map((event) => ({ ...event, metadata: { source: 'cron' } })),
  nextCursor,
  hasMore: nextCursor !== null,
  skippedTriggerIds: [],
  truncated: false,
  ...extra,
});

const schema: ScopedMetadataSchema = {
  fields: { source: 'string', count: 'number' },
  totalEventsAnalyzed: 15,
  skippedTriggerIds: [],
  truncated: false,
};

const OVERVIEW = { scope: 'all' as const };

describe('useEventsExplorer', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(eventRepository.getScopedMetadataSchema).mockResolvedValue(schema);
  });

  it('pages one global cursor, keeps the server order and sends the cursor back verbatim', async () => {
    vi.mocked(eventRepository.getScopedEvents).mockImplementation(async (_scope, params) => {
      if (params?.cursor === '2026-01-01T10:00:00Z|42') {
        return page(
          [
            { time: '2026-01-01T09:30:00Z', triggerId: 't2' },
            { time: '2026-01-01T09:00:00Z', triggerId: 't1' },
          ],
          '2026-01-01T09:00:00Z|7',
        );
      }
      if (params?.cursor === '2026-01-01T09:00:00Z|7') {
        return page([{ time: '2026-01-01T08:00:00Z', triggerId: 't1' }], null);
      }
      return page(
        [
          { time: '2026-01-01T11:00:00Z', triggerId: 't2' },
          { time: '2026-01-01T10:00:00Z', triggerId: 't1' },
        ],
        '2026-01-01T10:00:00Z|42',
      );
    });

    const { result } = renderHook(() => useEventsExplorer(OVERVIEW, { timeRange: '24h' }), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.events).toHaveLength(2));
    expect(result.current.hasMore).toBe(true);
    expect(result.current.nextCursor).toBe('2026-01-01T10:00:00Z|42');

    act(() => result.current.loadMore());
    await waitFor(() => expect(result.current.events).toHaveLength(4));
    act(() => result.current.loadMore());
    await waitFor(() => expect(result.current.events).toHaveLength(5));

    // Strictly descending across the three pages, no client-side re-sort.
    const times = result.current.events.map((event) => new Date(event.time).getTime());
    expect(times).toEqual([...times].sort((left, right) => right - left));
    expect(new Set(times).size).toBe(times.length);
    expect(result.current.hasMore).toBe(false);
    expect(result.current.nextCursor).toBeNull();

    const cursors = vi.mocked(eventRepository.getScopedEvents).mock.calls.map(([, p]) => p?.cursor);
    expect(cursors).toEqual([undefined, '2026-01-01T10:00:00Z|42', '2026-01-01T09:00:00Z|7']);
    expect(eventRepository.getScopedEvents).toHaveBeenCalledWith(
      OVERVIEW,
      expect.objectContaining({ sort: 'desc', from: 'now-24h' }),
    );
  });

  it('does not trust a page that reports has_more without a cursor', async () => {
    vi.mocked(eventRepository.getScopedEvents).mockResolvedValue(
      page([{ time: '2026-01-01T10:00:00Z', triggerId: 't1' }], null, { hasMore: true }),
    );

    const { result } = renderHook(() => useEventsExplorer(OVERVIEW, { timeRange: '24h' }), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.events).toHaveLength(1));
    expect(result.current.hasMore).toBe(false);
  });

  it('loads the merged schema from the schema endpoint', async () => {
    vi.mocked(eventRepository.getScopedEvents).mockResolvedValue(page([], null));

    const { result } = renderHook(() => useEventsExplorer(OVERVIEW, { timeRange: '24h' }), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.schema.totalEventsAnalyzed).toBe(15));
    expect(result.current.schema.fields).toEqual({ source: 'string', count: 'number' });
    expect(eventRepository.getScopedMetadataSchema).toHaveBeenCalledWith(OVERVIEW);
  });

  it('reads a group through the same hook with one group_id scope', async () => {
    vi.mocked(eventRepository.getScopedEvents).mockResolvedValue(
      page([{ time: '2026-01-01T10:00:00Z', triggerId: 't1' }], null),
    );

    const { result } = renderHook(
      () => useEventsExplorer({ groupId: 'g1' }, { timeRange: '24h', limit: 200 }),
      { wrapper: createWrapper() },
    );

    await waitFor(() => expect(result.current.events).toHaveLength(1));
    expect(eventRepository.getScopedEvents).toHaveBeenCalledWith(
      { groupId: 'g1' },
      expect.objectContaining({ limit: 200 }),
    );
    expect(eventRepository.getScopedMetadataSchema).toHaveBeenCalledWith({ groupId: 'g1' });
  });

  it('issues one events request and one schema request whatever the number of triggers', async () => {
    const triggerIds = Array.from({ length: 20 }, (_, index) => `t${index}`);
    vi.mocked(eventRepository.getScopedEvents).mockResolvedValue(
      page(
        triggerIds.map((triggerId) => ({ time: '2026-01-01T10:00:00Z', triggerId })),
        null,
      ),
    );

    const { result } = renderHook(
      () => useEventsExplorer({ triggerIds }, { timeRange: '24h' }),
      { wrapper: createWrapper() },
    );

    await waitFor(() => expect(result.current.events).toHaveLength(20));
    await waitFor(() => expect(result.current.schema.totalEventsAnalyzed).toBe(15));
    expect(eventRepository.getScopedEvents).toHaveBeenCalledTimes(1);
    expect(eventRepository.getScopedMetadataSchema).toHaveBeenCalledTimes(1);
  });

  it('exposes skipped trigger ids and the truncated flag', async () => {
    vi.mocked(eventRepository.getScopedEvents).mockResolvedValue(
      page([{ time: '2026-01-01T10:00:00Z', triggerId: 't2' }], null, {
        skippedTriggerIds: ['t1'],
        truncated: true,
      }),
    );

    const { result } = renderHook(
      () => useEventsExplorer({ triggerIds: ['t1', 't2'] }, { timeRange: '24h' }),
      { wrapper: createWrapper() },
    );

    await waitFor(() => expect(result.current.events).toHaveLength(1));
    expect(result.current.skippedTriggerIds).toEqual(['t1']);
    expect(result.current.truncated).toBe(true);
    expect(result.current.eventsError).toBeNull();
  });

  it('resets the cursor when the filter changes', async () => {
    vi.mocked(eventRepository.getScopedEvents).mockImplementation(async (_scope, params) =>
      params?.cursor
        ? page([{ time: '2026-01-01T09:00:00Z', triggerId: 't1' }], null)
        : page([{ time: '2026-01-01T10:00:00Z', triggerId: 't1' }], 'c1'),
    );

    const { result, rerender } = renderHook(
      ({ filter }: { filter: Record<string, string> }) =>
        useEventsExplorer(OVERVIEW, { timeRange: '24h', filter }),
      { wrapper: createWrapper(), initialProps: { filter: {} } },
    );

    await waitFor(() => expect(result.current.hasMore).toBe(true));
    act(() => result.current.loadMore());
    await waitFor(() => expect(result.current.events).toHaveLength(2));

    vi.mocked(eventRepository.getScopedEvents).mockClear();
    rerender({ filter: { source: 'cron' } });

    await waitFor(() => expect(result.current.events).toHaveLength(1));
    await waitFor(() => expect(result.current.hasMore).toBe(true));
    const calls = vi.mocked(eventRepository.getScopedEvents).mock.calls;
    expect(calls).toHaveLength(1);
    expect(calls[0][1]?.cursor).toBeUndefined();
    expect(calls[0][1]?.filter).toBe('{"source":"cron"}');
  });

  it('restarts from page 1 when the scope changes', async () => {
    vi.mocked(eventRepository.getScopedEvents).mockImplementation(async (_scope, params) =>
      params?.cursor
        ? page([{ time: '2026-01-01T09:00:00Z', triggerId: 't1' }], null)
        : page([{ time: '2026-01-01T10:00:00Z', triggerId: 't1' }], 'c1'),
    );

    const { result, rerender } = renderHook(
      ({ scope }: { scope: { owner: string } | { scope: 'all' } }) =>
        useEventsExplorer(scope, { timeRange: '24h' }),
      { wrapper: createWrapper(), initialProps: { scope: { scope: 'all' as const } } },
    );

    await waitFor(() => expect(result.current.hasMore).toBe(true));
    act(() => result.current.loadMore());
    await waitFor(() => expect(result.current.events).toHaveLength(2));

    vi.mocked(eventRepository.getScopedEvents).mockClear();
    rerender({ scope: { owner: 'personal' } });

    await waitFor(() => expect(result.current.events).toHaveLength(1));
    const calls = vi.mocked(eventRepository.getScopedEvents).mock.calls;
    expect(calls).toHaveLength(1);
    expect(calls[0][0]).toEqual({ owner: 'personal' });
    expect(calls[0][1]?.cursor).toBeUndefined();
  });

  it('fires nothing while the scope is null', () => {
    renderHook(() => useEventsExplorer(null, { timeRange: '24h' }), {
      wrapper: createWrapper(),
    });

    expect(eventRepository.getScopedEvents).not.toHaveBeenCalled();
    expect(eventRepository.getScopedMetadataSchema).not.toHaveBeenCalled();
  });
});
