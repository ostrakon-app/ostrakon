import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook } from '@testing-library/react';
import React from 'react';
import type { Account } from '@/domain/entities/Account';
import type { SSEBatchEventData } from '@/domain/entities/SSEEvent';
import type { StatsResponse } from '@/domain/entities/Stats';
import type { PublicTrigger, TriggerWithStats } from '@/domain/entities/Trigger';
import { getClientId } from '@/infrastructure/api/clientId';
import { useAuthStore } from '@/presentation/stores/authStore';
import { useSSEStatusStore } from '@/presentation/stores/sseStatusStore';
import { useWorkspaceStore } from '@/presentation/stores/workspaceStore';
import { useSSEAllEvents, useSSEPublicTriggerEvents, useSSETriggerEvents } from '../useSSE';

const mocks = vi.hoisted(() => ({ allEvents: vi.fn(), publicTriggerEvents: vi.fn(), triggerEvents: vi.fn() }));

// Keep the real payload mappers, stub only the network client so the test can
// drive the SSE callbacks by hand.
vi.mock('@/infrastructure/api/sseClient', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/infrastructure/api/sseClient')>();
  return {
    ...actual,
    createSSEClient: {
      ...actual.createSSEClient,
      allEvents: mocks.allEvents,
      publicTriggerEvents: mocks.publicTriggerEvents,
      triggerEvents: mocks.triggerEvents,
    },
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

const batchPayload = (accountId: string, clientId?: string): SSEBatchEventData => ({
  id: 'batch-1',
  type: 'batch_event',
  trigger_id: 'trigger-1',
  event_count: 2,
  event_time: '2026-11-15T13:31:00Z',
  source: { type: 'authenticated', account_id: accountId, auth_type: 'jwt', ...(clientId ? { client_id: clientId } : {}) },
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
const lastPublicClientConfig = () => mocks.publicTriggerEvents.mock.calls.at(-1)?.[1];
const lastTriggerClientConfig = () => mocks.triggerEvents.mock.calls.at(-1)?.[1];

describe('useSSEAllEvents batch events', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.allEvents.mockReturnValue(fakeClient);
    useSSEStatusStore.getState().reset();
    useWorkspaceStore.getState().setActiveWorkspace('personal');
    useAuthStore.setState({
      accessToken: 'token',
      tokenExpiry: Date.now() + 3_600_000,
      account,
      _hasHydrated: true,
    });
  });

  it('reconnects with the new owner when the workspace changes', () => {
    renderHook(() => useSSEAllEvents({}), { wrapper: createWrapper() });

    expect(lastClientConfig().owner).toBe('personal');
    expect(mocks.allEvents).toHaveBeenCalledTimes(1);

    act(() => {
      useWorkspaceStore.getState().setActiveWorkspace('org-1');
    });

    expect(mocks.allEvents).toHaveBeenCalledTimes(2);
    expect(lastClientConfig().owner).toBe('tenant:org-1');
    expect(fakeClient.disconnect).toHaveBeenCalled();
  });

  it('opens the global stream without an owner filter in the All workspace', () => {
    useWorkspaceStore.getState().setActiveWorkspace('all');

    renderHook(() => useSSEAllEvents({}), { wrapper: createWrapper() });

    expect(lastClientConfig().owner).toBeUndefined();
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

    act(() => lastClientConfig().onBatchEvent(batchPayload('account-1', getClientId())));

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
    act(() => lastClientConfig().onBatchEvent(batchPayload('account-1', getClientId())));

    const triggers = queryClient.getQueryData<TriggerWithStats[]>(['triggers']);
    expect(triggers?.[0].count).toBe(6);
    expect(triggers?.[0].totalEvents).toBe(6);
  });

  describe('tab echo filter', () => {
    const seed = (): TriggerWithStats => ({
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
    });

    const setup = () => {
      const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
      queryClient.setQueryData(['triggers'], [seed()]);
      const wrapper = ({ children }: { children: React.ReactNode }) => (
        <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
      );
      renderHook(() => useSSEAllEvents({}), { wrapper });
      return () => queryClient.getQueryData<TriggerWithStats[]>(['triggers'])?.[0].count;
    };

    const singleEvent = (clientId?: string) => ({
      type: 'event' as const,
      trigger_id: 'trigger-1',
      event_time: '2026-11-15T13:31:00Z',
      metadata: {},
      source: {
        type: 'authenticated' as const,
        account_id: 'account-1',
        auth_type: 'jwt' as const,
        ...(clientId ? { client_id: clientId } : {}),
      },
    });

    it('counts a batch of the same account emitted by another tab', () => {
      const count = setup();

      act(() => lastClientConfig().onBatchEvent(batchPayload('account-1', 'other-tab-0001')));

      expect(count()).toBe(7);
    });

    it('counts a same-account JWT batch that carries no client id', () => {
      const count = setup();

      act(() => lastClientConfig().onBatchEvent(batchPayload('account-1')));

      expect(count()).toBe(7);
    });

    it('ignores only this tab part of a flush mixed with another tab', () => {
      const count = setup();

      act(() => lastClientConfig().onBatchEvent(batchPayload('account-1', getClientId())));
      act(() => lastClientConfig().onBatchEvent(batchPayload('account-1', 'other-tab-0001')));

      expect(count()).toBe(7);
    });

    it('counts a single event once: own echo ignored, other tab counted', () => {
      const count = setup();

      act(() => lastClientConfig().onEvent(singleEvent(getClientId())));
      expect(count()).toBe(5);

      act(() => lastClientConfig().onEvent(singleEvent('other-tab-0001')));
      expect(count()).toBe(6);
    });
  });
});

describe('useSSEPublicTriggerEvents batch events', () => {
  const publicTrigger = (totalEvents: number): PublicTrigger => ({
    id: 'trigger-1',
    name: 'Global Clicker',
    color: null,
    tags: [],
    owner: 'BeCounted',
    ownerType: 'system',
    allowPublicEvents: true,
    eventMode: 'both',
    maxBatchSize: null,
    totalEvents,
  });

  const stats = (total: number): StatsResponse => ({
    triggerId: 'trigger-1',
    total,
    from: 'now-24h',
    to: '',
    buckets: [],
  });

  beforeEach(() => {
    vi.clearAllMocks();
    mocks.publicTriggerEvents.mockReturnValue(fakeClient);
    useSSEStatusStore.getState().reset();
  });

  it('increments the all-time counter and stats once per public batch event', () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    queryClient.setQueryData(['publicTrigger', 'trigger-1'], publicTrigger(22));
    queryClient.setQueryData(['publicTriggerStats', 'trigger-1'], stats(22));

    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    renderHook(() => useSSEPublicTriggerEvents('trigger-1'), { wrapper });

    act(() => lastPublicClientConfig().onBatchEvent(publicBatchPayload()));

    const trigger = queryClient.getQueryData<PublicTrigger>(['publicTrigger', 'trigger-1']);
    const triggerStats = queryClient.getQueryData<StatsResponse>(['publicTriggerStats', 'trigger-1']);
    expect(trigger?.totalEvents).toBe(23);
    expect(triggerStats?.total).toBe(23);
  });

  it('applies the event_count of an aggregated batch', () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    queryClient.setQueryData(['publicTrigger', 'trigger-1'], publicTrigger(10));
    queryClient.setQueryData(['publicTriggerStats', 'trigger-1'], stats(10));

    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    renderHook(() => useSSEPublicTriggerEvents('trigger-1'), { wrapper });

    act(() =>
      lastPublicClientConfig().onBatchEvent({
        id: 'batch-1',
        type: 'batch_event',
        trigger_id: 'trigger-1',
        event_count: 3,
        event_time: '2026-11-15T13:31:00Z',
        source: { type: 'public' },
      })
    );

    expect(queryClient.getQueryData<PublicTrigger>(['publicTrigger', 'trigger-1'])?.totalEvents).toBe(13);
    expect(queryClient.getQueryData<StatsResponse>(['publicTriggerStats', 'trigger-1'])?.total).toBe(13);
  });
});

describe('useSSETriggerEvents batch events', () => {
  const triggerSeed = (): TriggerWithStats => ({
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
  });

  beforeEach(() => {
    vi.clearAllMocks();
    mocks.triggerEvents.mockReturnValue(fakeClient);
    useSSEStatusStore.getState().reset();
    useAuthStore.setState({
      accessToken: 'token',
      tokenExpiry: Date.now() + 3_600_000,
      account,
      _hasHydrated: true,
    });
  });

  it('applies an external batch event to the trigger caches without a consumer callback', () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    queryClient.setQueryData(['triggers'], [triggerSeed()]);
    queryClient.setQueryData(['trigger', 'trigger-1'], triggerSeed());

    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    renderHook(() => useSSETriggerEvents('trigger-1'), { wrapper });

    act(() => lastTriggerClientConfig().onBatchEvent(batchPayload('account-2')));

    expect(queryClient.getQueryData<TriggerWithStats[]>(['triggers'])?.[0].count).toBe(7);
    expect(queryClient.getQueryData<TriggerWithStats>(['trigger', 'trigger-1'])?.totalEvents).toBe(7);
  });
});

describe('useSSETriggerEvents range bounds', () => {
  const seed = (): TriggerWithStats =>
    ({ id: 'trigger-1', count: 5, totalEvents: 5 }) as unknown as TriggerWithStats;
  const pastKey = ['trigger', 'trigger-1', 'custom', '2020-01-01T00:00:00.000Z', '2020-01-03T00:00:00.000Z', '1h'];
  const liveKey = ['trigger', 'trigger-1', '24h', undefined, undefined, '1h'];

  beforeEach(() => {
    vi.clearAllMocks();
    mocks.triggerEvents.mockReturnValue(fakeClient);
    useAuthStore.setState({ accessToken: 'token', tokenExpiry: Date.now() + 3_600_000, account, _hasHydrated: true });
  });

  it('does not bump a custom range that ended in the past, but bumps a live range', () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    queryClient.setQueryData(pastKey, seed());
    queryClient.setQueryData(liveKey, seed());
    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    renderHook(() => useSSETriggerEvents('trigger-1'), { wrapper });

    act(() => lastTriggerClientConfig().onBatchEvent(batchPayload('account-2')));

    expect(queryClient.getQueryData<TriggerWithStats>(pastKey)?.count).toBe(5);
    expect(queryClient.getQueryData<TriggerWithStats>(liveKey)?.count).toBe(7);
  });
});
