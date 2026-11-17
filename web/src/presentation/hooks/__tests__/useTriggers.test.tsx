import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import { toast } from 'sonner';
import { Trigger } from '@/domain/entities/Trigger';
import { triggerRepository, eventRepository } from '@/infrastructure/repositories';
import { useWorkspaceStore } from '../../stores/workspaceStore';
import { useTriggers, useTriggersUnscoped, useTrigger, useCreateTrigger, useUpdateTrigger, useDeleteTrigger, useTriggerEvent } from '../useTriggers';

vi.mock('@/infrastructure/repositories', () => ({
  triggerRepository: {
    getAll: vi.fn(),
    getById: vi.fn(),
    create: vi.fn(),
    update: vi.fn(),
    delete: vi.fn(),
  },
  eventRepository: {
    getStats: vi.fn(),
    getScopedStats: vi.fn(),
    create: vi.fn(),
  },
  apiKeyRepository: {},
  authRepository: {},
  publicTriggerRepository: {},
}));

vi.mock('@/domain/models/triggerModel', () => ({
  enrichTriggerWithStats: (trigger: Trigger, buckets: unknown[]) => ({
    ...trigger,
    count: 0,
    trend: [],
    buckets,
    totalTriggers: '0',
    colorClass: '',
    bgClass: '',
    strokeColor: '',
    icon: '',
  }),
}));

vi.mock('sonner', () => ({
  toast: { error: vi.fn() },
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string) => key,
    i18n: { language: 'en' },
  }),
}));

const createWrapper = () => {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
};

const createClientWrapper = () => {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const wrapper = ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  return { queryClient, wrapper };
};

const mockTrigger: Trigger = {
  id: 'trigger-1',
  name: 'Test Trigger',
  slug: 'test-trigger',
  color: '#000',
  tags: ['test'],
  accountId: 'user-1',
  createdAt: '2024-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'both',
  maxBatchSize: null,
  totalEvents: 5,
  groupId: null,
};

describe('useTriggers', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useWorkspaceStore.getState().setActiveWorkspace('personal');
  });

  it('fetches triggers with stats when stats params are given', async () => {
    vi.mocked(triggerRepository.getAll).mockResolvedValue([mockTrigger]);
    vi.mocked(eventRepository.getScopedStats).mockResolvedValue({
      triggers: { 'trigger-1': [{ time: '2024-01-01', count: 5 }] },
      skippedTriggerIds: [],
      truncated: false,
    });

    const { result } = renderHook(() => useTriggers(undefined, { interval: '1h' }), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data).toHaveLength(1);
    expect(result.current.data![0].id).toBe('trigger-1');
    expect(result.current.data![0].buckets).toEqual([{ time: '2024-01-01', count: 5 }]);
    expect(eventRepository.getScopedStats).toHaveBeenCalledTimes(1);
  });

  it('skips stats when no stats params are given', async () => {
    vi.mocked(triggerRepository.getAll).mockResolvedValue([mockTrigger]);

    const { result } = renderHook(() => useTriggers(), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data).toHaveLength(1);
    expect(eventRepository.getScopedStats).not.toHaveBeenCalled();
  });

  it('handles empty triggers list', async () => {
    vi.mocked(triggerRepository.getAll).mockResolvedValue([]);

    const { result } = renderHook(() => useTriggers(), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data).toEqual([]);
  });

  it('passes tags parameter to query', async () => {
    vi.mocked(triggerRepository.getAll).mockResolvedValue([]);

    const { result } = renderHook(() => useTriggers('production'), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(triggerRepository.getAll).toHaveBeenCalledWith('production', 'personal');
  });

  it('passes statsParams to the event repository', async () => {
    vi.mocked(triggerRepository.getAll).mockResolvedValue([mockTrigger]);
    vi.mocked(eventRepository.getScopedStats).mockResolvedValue({
      triggers: { 'trigger-1': [{ time: '2024-01-01', count: 5 }] },
      skippedTriggerIds: [],
      truncated: false,
    });

    const { result } = renderHook(
      () => useTriggers(undefined, { from: 'now-24h', interval: '1h' }),
      { wrapper: createWrapper() },
    );

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(eventRepository.getScopedStats).toHaveBeenCalledWith(
      { owner: 'personal' },
      { from: 'now-24h', interval: '1h' },
    );
  });

  it('scopes the query to the active workspace owner', async () => {
    vi.mocked(triggerRepository.getAll).mockResolvedValue([]);
    useWorkspaceStore.getState().setActiveWorkspace('org-1');

    const { result } = renderHook(() => useTriggers(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(triggerRepository.getAll).toHaveBeenCalledWith(undefined, 'tenant:org-1');
  });

  it('refetches when the workspace changes (new cache key)', async () => {
    vi.mocked(triggerRepository.getAll).mockResolvedValue([]);
    const { result } = renderHook(() => useTriggers(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(triggerRepository.getAll).toHaveBeenCalledWith(undefined, 'personal');

    act(() => {
      useWorkspaceStore.getState().setActiveWorkspace('org-2');
    });

    await waitFor(() =>
      expect(triggerRepository.getAll).toHaveBeenCalledWith(undefined, 'tenant:org-2'),
    );
    expect(triggerRepository.getAll).toHaveBeenCalledTimes(2);
  });

  it('lists every workspace with owner=all in the All workspace', async () => {
    vi.mocked(triggerRepository.getAll).mockResolvedValue([]);
    useWorkspaceStore.getState().setActiveWorkspace('all');

    const { result } = renderHook(() => useTriggers(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(triggerRepository.getAll).toHaveBeenCalledWith(undefined, 'all');
  });

  it('falls back to the default workspace on a 403', async () => {
    const forbidden = Object.assign(new Error('not a member of this tenant'), { status: 403 });
    vi.mocked(triggerRepository.getAll).mockImplementation((_tags, owner) =>
      owner === 'tenant:org-1' ? Promise.reject(forbidden) : Promise.resolve([]),
    );
    useWorkspaceStore.getState().setActiveWorkspace('org-1');

    const { result } = renderHook(() => useTriggers(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data).toEqual([]);
    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe('all');
    expect(useWorkspaceStore.getState().chosen).toBe(false);
    expect(toast.error).toHaveBeenCalledWith('workspace.lostAccess');
    expect(toast.error).toHaveBeenCalledTimes(1);
  });

  it('rethrows non-403 errors', async () => {
    vi.mocked(triggerRepository.getAll).mockRejectedValue(new Error('network down'));

    const { result } = renderHook(() => useTriggers(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe('personal');
    expect(toast.error).not.toHaveBeenCalled();
  });
});

describe('useTriggersUnscoped', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useWorkspaceStore.getState().setActiveWorkspace('personal');
  });

  it('ignores the active workspace owner', async () => {
    vi.mocked(triggerRepository.getAll).mockResolvedValue([]);
    useWorkspaceStore.getState().setActiveWorkspace('org-1');

    const { result } = renderHook(() => useTriggersUnscoped(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(triggerRepository.getAll).toHaveBeenCalledWith(undefined, undefined);
  });
});

describe('useTrigger', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('fetches single trigger details', async () => {
    vi.mocked(triggerRepository.getById).mockResolvedValue(mockTrigger);
    vi.mocked(eventRepository.getStats).mockResolvedValue({ triggerId: 'trigger-1', total: 0, from: '', to: '', buckets: [] });

    const { result } = renderHook(() => useTrigger('trigger-1'), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data?.id).toBe('trigger-1');
    expect(triggerRepository.getById).toHaveBeenCalledWith('trigger-1');
  });

  it('does not fetch when triggerId is empty', () => {
    vi.mocked(triggerRepository.getById).mockResolvedValue(mockTrigger);

    const { result } = renderHook(() => useTrigger(''), {
      wrapper: createWrapper(),
    });

    expect(result.current.fetchStatus).toBe('idle');
    expect(triggerRepository.getById).not.toHaveBeenCalled();
  });

  it('shares one cache entry between callers that omit the interval', async () => {
    vi.mocked(triggerRepository.getById).mockResolvedValue(mockTrigger);
    vi.mocked(eventRepository.getStats).mockResolvedValue({
      triggerId: 'trigger-1',
      total: 0,
      from: '',
      to: '',
      buckets: [],
    });

    const { result } = renderHook(
      () => ({
        plain: useTrigger('trigger-1'),
        withInterval: useTrigger('trigger-1', '24h', null, '1h'),
      }),
      { wrapper: createWrapper() },
    );

    await waitFor(() => expect(result.current.plain.isSuccess).toBe(true));
    await waitFor(() => expect(result.current.withInterval.isSuccess).toBe(true));
    expect(triggerRepository.getById).toHaveBeenCalledTimes(1);
  });

  describe('range bounds', () => {
    const emptyStats = { triggerId: 'trigger-1', total: 0, from: '', to: '', buckets: [] };
    const from = new Date('2026-11-01T00:00:00.000Z');

    it('sends both bounds of a custom range', async () => {
      vi.mocked(triggerRepository.getById).mockResolvedValue(mockTrigger);
      vi.mocked(eventRepository.getStats).mockResolvedValue(emptyStats);
      const to = new Date('2026-11-03T23:59:59.999Z');

      const { result } = renderHook(() => useTrigger('trigger-1', 'custom', { from, to }), {
        wrapper: createWrapper(),
      });

      await waitFor(() => expect(result.current.isSuccess).toBe(true));
      expect(eventRepository.getStats).toHaveBeenCalledWith('trigger-1', {
        from: '2026-11-01T00:00:00.000Z',
        to: '2026-11-03T23:59:59.999Z',
        interval: '6h',
      });
    });

    it('issues two requests for the same start and different ends', async () => {
      vi.mocked(triggerRepository.getById).mockResolvedValue(mockTrigger);
      vi.mocked(eventRepository.getStats).mockResolvedValue(emptyStats);

      const { result } = renderHook(
        () => ({
          short: useTrigger('trigger-1', 'custom', { from, to: new Date('2026-11-03T00:00:00.000Z') }, '1d'),
          long: useTrigger('trigger-1', 'custom', { from, to: new Date('2026-11-09T00:00:00.000Z') }, '1d'),
        }),
        { wrapper: createWrapper() },
      );

      await waitFor(() => expect(result.current.short.isSuccess).toBe(true));
      await waitFor(() => expect(result.current.long.isSuccess).toBe(true));
      const tos = vi.mocked(eventRepository.getStats).mock.calls.map(([, params]) => params?.to);
      expect(tos).toEqual(expect.arrayContaining(['2026-11-03T00:00:00.000Z', '2026-11-09T00:00:00.000Z']));
      expect(eventRepository.getStats).toHaveBeenCalledTimes(2);
    });

    it('sends no upper bound for a relative range', async () => {
      vi.mocked(triggerRepository.getById).mockResolvedValue(mockTrigger);
      vi.mocked(eventRepository.getStats).mockResolvedValue(emptyStats);

      const { result } = renderHook(() => useTrigger('trigger-1', '24h'), { wrapper: createWrapper() });

      await waitFor(() => expect(result.current.isSuccess).toBe(true));
      const params = vi.mocked(eventRepository.getStats).mock.calls[0][1];
      expect(params).not.toHaveProperty('to');
    });
  });
});

describe('useCreateTrigger', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('creates a trigger successfully', async () => {
    const newTrigger = { ...mockTrigger, id: 'trigger-new', name: 'New' };
    vi.mocked(triggerRepository.create).mockResolvedValue(newTrigger);

    const { result } = renderHook(() => useCreateTrigger(), {
      wrapper: createWrapper(),
    });

    result.current.mutate({
      name: 'New',
      color: '#000',
      tags: [],
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(triggerRepository.create).toHaveBeenCalledWith({
      name: 'New',
      color: '#000',
      tags: [],
    });
  });
});

describe('useUpdateTrigger', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('updates a trigger successfully', async () => {
    const updated = { ...mockTrigger, name: 'Updated' };
    vi.mocked(triggerRepository.update).mockResolvedValue(updated);

    const { result } = renderHook(() => useUpdateTrigger(), {
      wrapper: createWrapper(),
    });

    result.current.mutate({ id: 'trigger-1', data: { name: 'Updated' } });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(triggerRepository.update).toHaveBeenCalledWith('trigger-1', { name: 'Updated' });
  });

  it('sends the cached updatedAt as version', async () => {
    vi.mocked(triggerRepository.update).mockResolvedValue({ ...mockTrigger, updatedAt: 'v2' });
    const { queryClient, wrapper } = createClientWrapper();
    queryClient.setQueryData(['trigger', 'trigger-1'], { ...mockTrigger, updatedAt: 'v1' });

    const { result } = renderHook(() => useUpdateTrigger(), { wrapper });
    result.current.mutate({ id: 'trigger-1', data: { name: 'Updated' } });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(triggerRepository.update).toHaveBeenCalledWith('trigger-1', { name: 'Updated', version: 'v1' });
  });

  it('reloads the trigger and shows a message on 409 stale_update, without retrying', async () => {
    const err = Object.assign(new Error('stale'), { status: 409, data: { error: 'stale_update' } });
    vi.mocked(triggerRepository.update).mockRejectedValue(err);
    const { queryClient, wrapper } = createClientWrapper();
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries');

    const { result } = renderHook(() => useUpdateTrigger(), { wrapper });
    result.current.mutate({ id: 'trigger-1', data: { visibility: 'public' } });

    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['trigger', 'trigger-1'] });
    expect(toast.error).toHaveBeenCalledWith('staleTrigger');
    expect(triggerRepository.update).toHaveBeenCalledTimes(1);
  });

  it('does not show the stale message on a name conflict', async () => {
    const err = Object.assign(new Error('exists'), { status: 409, data: { error: 'name_exists' } });
    vi.mocked(triggerRepository.update).mockRejectedValue(err);

    const { result } = renderHook(() => useUpdateTrigger(), { wrapper: createWrapper() });
    result.current.mutate({ id: 'trigger-1', data: { name: 'x' } });

    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(toast.error).not.toHaveBeenCalled();
  });
});

describe('useDeleteTrigger', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('deletes a trigger successfully', async () => {
    vi.mocked(triggerRepository.delete).mockResolvedValue(undefined);

    const { result } = renderHook(() => useDeleteTrigger(), {
      wrapper: createWrapper(),
    });

    result.current.mutate('trigger-1');

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(triggerRepository.delete).toHaveBeenCalledWith('trigger-1');
  });
});

describe('useTriggerEvent', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('fires an event successfully', async () => {
    vi.mocked(eventRepository.create).mockResolvedValue({} as never);

    const { result } = renderHook(() => useTriggerEvent(), {
      wrapper: createWrapper(),
    });

    result.current.mutate({ triggerId: 'trigger-1' });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(eventRepository.create).toHaveBeenCalledWith('trigger-1', undefined);
  });

  it('passes metadata to event creation', async () => {
    vi.mocked(eventRepository.create).mockResolvedValue({} as never);
    const metadata = { source: 'test' };

    const { result } = renderHook(() => useTriggerEvent(), {
      wrapper: createWrapper(),
    });

    result.current.mutate({ triggerId: 'trigger-1', metadata });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(eventRepository.create).toHaveBeenCalledWith('trigger-1', metadata);
  });
});
