import { act, renderHook } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import React from 'react';
import { useSSEAllEvents } from '../useSSE';
import { useAuthStore } from '@/presentation/stores/authStore';
import { useSSEStatusStore } from '@/presentation/stores/sseStatusStore';
import type { Account } from '@/domain/entities/Account';
import type { SSEBatchEventData } from '@/domain/entities/SSEEvent';
import type { TriggerWithStats } from '@/domain/entities/Trigger';

const mocks = vi.hoisted(() => ({ allEvents: vi.fn() }));

// Keep the real payload mappers, stub only the network client so the test can
// drive the SSE callbacks by hand.
vi.mock('@/infrastructure/api/sseClient', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/infrastructure/api/sseClient')>();
  return {
    ...actual,
    createSSEClient: { ...actual.createSSEClient, allEvents: mocks.allEvents },
  };
});

const fakeClient = {
  connect: vi.fn(),
  disconnect: vi.fn(),
  reconnect: vi.fn(),
};

const account: Account = {
  id: 'account-1',
  plan: 'free',
  limits: { maxTriggers: 5, rpm: 10, retention: '30d', isUnlimited: false },
  createdAt: '2026-01-01T00:00:00Z',
};

const batchPayload = (accountId: string): SSEBatchEventData => ({
  id: 'batch-1',
  type: 'batch_event',
  trigger_id: 'trigger-1',
  event_count: 2,
  event_time: '2026-11-15T13:31:00Z',
  source: { type: 'authenticated', account_id: accountId, auth_type: 'jwt' },
});

const publicBatchPayload = (): SSEBatchEventData => ({
  id: 'batch-2',
  type: 'batch_event',
  trigger_id: 'trigger-1',
  event_count: 1,
  event_time: '2026-11-15T13:31:01Z',
  source: { type: 'public' },
});

const createWrapper = () => {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
};

const lastClientConfig = () => mocks.allEvents.mock.calls.at(-1)?.[0];

describe('useSSEAllEvents batch events', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.allEvents.mockReturnValue(fakeClient);
    useSSEStatusStore.getState().reset();
    useAuthStore.setState({
      accessToken: 'token',
      tokenExpiry: Date.now() + 3_600_000,
      account,
      _hasHydrated: true,
    });
  });

  it('forwards a batch event from another account to onBatchEvent', () => {
    const onBatchEvent = vi.fn();
    renderHook(() => useSSEAllEvents({ onBatchEvent }), { wrapper: createWrapper() });

    act(() => lastClientConfig().onBatchEvent(batchPayload('account-2')));

    expect(onBatchEvent).toHaveBeenCalledWith({
      id: 'batch-1',
      triggerId: 'trigger-1',
      eventCount: 2,
      eventTime: '2026-11-15T13:31:00Z',
      source: { type: 'authenticated', accountId: 'account-2', authType: 'jwt' },
    });
  });

  it('forwards our own JWT batch event to onBatchEvent', () => {
    // The dashboard "Fire" button posts with the JWT, so its own event takes
    // the early-return branch that skips the cache increments.
    const onBatchEvent = vi.fn();
    renderHook(() => useSSEAllEvents({ onBatchEvent }), { wrapper: createWrapper() });

    act(() => lastClientConfig().onBatchEvent(batchPayload('account-1')));

    expect(onBatchEvent).toHaveBeenCalledTimes(1);
    expect(onBatchEvent.mock.calls[0][0].triggerId).toBe('trigger-1');
  });

  it('counts only the public part of a mixed batch, not our own events', () => {
    // The fix splits a mixed flush by source: `[anon, own, own]` becomes one
    // public batch (count 1) and one own batch (count 2). Our own events are
    // already counted by the fire mutation, so the SSE cache update must add
    // only the public event.
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const seed: TriggerWithStats = {
      id: 'trigger-1',
      name: 'nas-cron',
      slug: null,
      color: null,
      tags: [],
      accountId: 'account-1',
      createdAt: '2026-01-01T00:00:00Z',
      allowPublicEvents: false,
      eventMode: 'both',
      maxBatchSize: null,
      totalEvents: 5,
      groupId: null,
      count: 5,
      trend: [5],
      buckets: [{ time: '2026-11-15T13:00:00Z', count: 5 }],
      totalTriggers: '1',
      colorClass: '',
      bgClass: '',
      strokeColor: '#60a5fa',
      icon: 'bolt',
    };
    queryClient.setQueryData(['triggers'], [seed]);

    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    renderHook(() => useSSEAllEvents({}), { wrapper });

    act(() => lastClientConfig().onBatchEvent(publicBatchPayload()));
    act(() => lastClientConfig().onBatchEvent(batchPayload('account-1')));

    const triggers = queryClient.getQueryData<TriggerWithStats[]>(['triggers']);
    expect(triggers?.[0].count).toBe(6);
    expect(triggers?.[0].totalEvents).toBe(6);
  });
});
