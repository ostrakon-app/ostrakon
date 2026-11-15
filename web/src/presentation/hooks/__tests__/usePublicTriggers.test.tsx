import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import type { TriggerEventsResponse } from '@/domain/entities/Event';
import type { PublicTriggerListResponse } from '@/domain/entities/Trigger';
import { publicTriggerRepository } from '@/infrastructure/repositories';
import { usePublicTriggerEvents, usePublicTriggers } from '../usePublicTriggers';

vi.mock('@/infrastructure/repositories', () => ({
  publicTriggerRepository: {
    getAll: vi.fn(),
    getById: vi.fn(),
    getStats: vi.fn(),
    getEvents: vi.fn(),
    createEvent: vi.fn(),
  },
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
          owner: 'BeCounted',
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

    expect(publicTriggerRepository.getStats).not.toHaveBeenCalled();
    expect(result.current.data?.pages[0].triggers[0].count).toBe(10);
  });
});
