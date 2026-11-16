import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import { Trigger } from '@/domain/entities/Trigger';
import { eventRepository } from '@/infrastructure/repositories';
import { useGroupTriggers } from '@/presentation/hooks/useGroups';
import { useGroupEventsExplorer } from '../useGroupEventsExplorer';

vi.mock('@/infrastructure/repositories', () => ({
  eventRepository: {
    getEvents: vi.fn(),
    getMetadataSchema: vi.fn(),
  },
  apiKeyRepository: {},
  authRepository: {},
  triggerRepository: {},
  publicTriggerRepository: {},
}));

vi.mock('@/presentation/hooks/useGroups', () => ({
  useGroupTriggers: vi.fn(),
}));

const createWrapper = () => {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
};

const trigger = (id: string): Trigger => ({
  id,
  name: id,
  slug: id,
  color: null,
  tags: [],
  accountId: 'account-1',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'both',
  maxBatchSize: null,
  totalEvents: 0,
  groupId: 'g1',
});

const GROUP_TRIGGERS = [trigger('t1'), trigger('t2')];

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

describe('useGroupEventsExplorer', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(useGroupTriggers).mockReturnValue({
      data: GROUP_TRIGGERS,
      isLoading: false,
    } as unknown as ReturnType<typeof useGroupTriggers>);
    vi.mocked(eventRepository.getMetadataSchema).mockImplementation(async (triggerId) => ({
      triggerId,
      fields: {},
      totalEventsAnalyzed: 0,
    }));
    vi.mocked(eventRepository.getEvents).mockImplementation(async (triggerId, params) => {
      if (triggerId === 't1') {
        return params?.cursor
          ? eventsResponse('t1', '2026-01-01T09:00:00Z', null, false)
          : eventsResponse('t1', '2026-01-01T10:00:00Z', 'cursor-t1', true);
      }
      return eventsResponse('t2', '2026-01-01T11:00:00Z', null, false);
    });
  });

  it('pages by cursor per trigger, merges chronologically and stops when exhausted', async () => {
    const { result } = renderHook(() => useGroupEventsExplorer('g1'), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.events).toHaveLength(2));
    expect(result.current.events.map((event) => event.triggerId)).toEqual(['t2', 't1']);
    expect(result.current.hasMore).toBe(true);

    act(() => result.current.loadMore());

    await waitFor(() => expect(result.current.events).toHaveLength(3));
    expect(result.current.events.map((event) => event.time)).toEqual([
      '2026-01-01T11:00:00Z',
      '2026-01-01T10:00:00Z',
      '2026-01-01T09:00:00Z',
    ]);
    expect(result.current.hasMore).toBe(false);

    const calls = vi.mocked(eventRepository.getEvents).mock.calls;
    // 2 first-page calls, then only t1 (t2 is exhausted) with its cursor.
    expect(calls).toHaveLength(3);
    expect(calls[2][0]).toBe('t1');
    expect(calls[2][1]?.cursor).toBe('cursor-t1');
  });

  it('resets the cursors when the filter changes', async () => {
    const { result, rerender } = renderHook(
      ({ filter }: { filter: Record<string, string> }) =>
        useGroupEventsExplorer('g1', { filter }),
      { wrapper: createWrapper(), initialProps: { filter: {} } },
    );

    await waitFor(() => expect(result.current.hasMore).toBe(true));
    act(() => result.current.loadMore());
    await waitFor(() => expect(result.current.events).toHaveLength(3));

    vi.mocked(eventRepository.getEvents).mockClear();
    rerender({ filter: { source: 'cron' } });

    await waitFor(() => expect(result.current.events).toHaveLength(2));
    await waitFor(() => expect(result.current.hasMore).toBe(true));
    const calls = vi.mocked(eventRepository.getEvents).mock.calls;
    expect(calls).toHaveLength(2);
    expect(calls.every(([, params]) => params?.cursor === undefined)).toBe(true);
    expect(calls.every(([, params]) => params?.filter === '{"source":"cron"}')).toBe(true);
  });
});
