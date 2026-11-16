import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import type { Pane } from '@/domain/entities/Pane';
import { eventRepository } from '@/infrastructure/repositories';
import { usePaneEvents } from '../usePanes';

vi.mock('@/infrastructure/repositories', () => ({
  paneRepository: {},
  eventRepository: {
    getEvents: vi.fn(),
    getScopedEvents: vi.fn(),
  },
}));

const createWrapper = () => {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
};

const groupPane: Pane = {
  id: 'pane-1',
  accountId: 'acc-1',
  scopeType: 'group',
  scopeId: 'g1',
  name: 'Group activity',
  config: { viz: 'bars', dimension: 'hour', range: '24h', interval: '1h' },
  pinned: true,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

const scopedPage = (count: number, extra: Record<string, unknown> = {}) => ({
  events: Array.from({ length: count }, (_, index) => ({
    time: '2026-01-01T10:00:00Z',
    triggerId: `t${index}`,
    metadata: {},
  })),
  nextCursor: null,
  hasMore: false,
  skippedTriggerIds: [],
  truncated: false,
  ...extra,
});

describe('usePaneEvents', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('reads a group pane with one group-scoped request, whatever the number of triggers', async () => {
    vi.mocked(eventRepository.getScopedEvents).mockResolvedValue(scopedPage(30));

    const { result } = renderHook(() => usePaneEvents(groupPane), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.events).toHaveLength(30));
    expect(eventRepository.getScopedEvents).toHaveBeenCalledTimes(1);
    expect(eventRepository.getScopedEvents).toHaveBeenCalledWith(
      { groupId: 'g1' },
      expect.objectContaining({ from: 'now-24h', sort: 'desc', limit: 200 }),
    );
    expect(eventRepository.getEvents).not.toHaveBeenCalled();
    expect(result.current.isSampled).toBe(false);
  });

  it('flags a group pane as sampled when the page is full or the scope truncated', async () => {
    vi.mocked(eventRepository.getScopedEvents).mockResolvedValue(
      scopedPage(2, { hasMore: true, nextCursor: 'c' }),
    );

    const { result } = renderHook(() => usePaneEvents(groupPane), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.isSampled).toBe(true));
  });

  it('keeps trigger panes on the per-trigger endpoint', async () => {
    vi.mocked(eventRepository.getEvents).mockResolvedValue({
      triggerId: 'trig-1',
      events: [],
      nextCursor: null,
      hasMore: false,
    });

    renderHook(() => usePaneEvents({ ...groupPane, scopeType: 'trigger', scopeId: 'trig-1' }), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(eventRepository.getEvents).toHaveBeenCalledTimes(1));
    expect(eventRepository.getScopedEvents).not.toHaveBeenCalled();
  });
});
