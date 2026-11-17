import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import type { Pane } from '@/domain/entities/Pane';
import { paneRepository } from '@/infrastructure/repositories';
import {
  useCreatePane,
  useDeletePane,
  usePanes,
  usePinPane,
  usePinnedPanes,
  useReorderPanes,
  useSetPaneWidth,
} from '../usePanes';

vi.mock('@/infrastructure/repositories', () => ({
  paneRepository: {
    listByTrigger: vi.fn(),
    listByGroup: vi.fn(),
    listPinned: vi.fn(),
    create: vi.fn(),
    update: vi.fn(),
    delete: vi.fn(),
    pin: vi.fn(),
    reorder: vi.fn(),
  },
  eventRepository: {
    getEvents: vi.fn(),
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

const mockPane: Pane = {
  id: 'pane-1',
  accountId: 'acc-1',
  scopeType: 'trigger',
  scopeId: 'trig-1',
  name: 'Hourly activity',
  config: { viz: 'bars', dimension: 'hour', range: '24h', interval: '1h' },
  pinned: false,
  position: 0,
  width: 'half',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

describe('usePanes', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('lists trigger panes', async () => {
    vi.mocked(paneRepository.listByTrigger).mockResolvedValue([mockPane]);

    const { result } = renderHook(() => usePanes('trigger', 'trig-1'), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(paneRepository.listByTrigger).toHaveBeenCalledWith('trig-1');
    expect(result.current.data).toEqual([mockPane]);
  });

  it('lists group panes', async () => {
    vi.mocked(paneRepository.listByGroup).mockResolvedValue([
      { ...mockPane, scopeType: 'group', scopeId: 'group-1' },
    ]);

    const { result } = renderHook(() => usePanes('group', 'group-1'), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(paneRepository.listByGroup).toHaveBeenCalledWith('group-1');
    expect(result.current.data?.[0].scopeType).toBe('group');
  });

  it('does not fetch without a scope id', () => {
    const { result } = renderHook(() => usePanes('trigger', undefined), {
      wrapper: createWrapper(),
    });

    expect(result.current.fetchStatus).toBe('idle');
    expect(paneRepository.listByTrigger).not.toHaveBeenCalled();
  });

  it('lists pinned panes', async () => {
    vi.mocked(paneRepository.listPinned).mockResolvedValue([{ ...mockPane, pinned: true }]);

    const { result } = renderHook(() => usePinnedPanes(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(paneRepository.listPinned).toHaveBeenCalledTimes(1);
    expect(result.current.data?.[0].pinned).toBe(true);
  });
});

describe('pane mutations', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('creates a pane', async () => {
    vi.mocked(paneRepository.create).mockResolvedValue(mockPane);
    const { result } = renderHook(() => useCreatePane(), { wrapper: createWrapper() });

    result.current.mutate({
      scopeType: 'trigger',
      scopeId: 'trig-1',
      name: 'Hourly activity',
      config: { viz: 'bars', dimension: 'hour', range: '24h', interval: '1h' },
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(paneRepository.create).toHaveBeenCalledWith({
      scopeType: 'trigger',
      scopeId: 'trig-1',
      name: 'Hourly activity',
      config: { viz: 'bars', dimension: 'hour', range: '24h', interval: '1h' },
    });
  });

  it('pins a pane', async () => {
    vi.mocked(paneRepository.pin).mockResolvedValue({ ...mockPane, pinned: true });
    const { result } = renderHook(() => usePinPane(), { wrapper: createWrapper() });

    result.current.mutate({ id: 'pane-1', pinned: true });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(paneRepository.pin).toHaveBeenCalledWith('pane-1', true);
  });

  it('deletes a pane', async () => {
    vi.mocked(paneRepository.delete).mockResolvedValue(undefined);
    const { result } = renderHook(() => useDeletePane(), { wrapper: createWrapper() });

    result.current.mutate('pane-1');

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(paneRepository.delete).toHaveBeenCalledWith('pane-1');
  });
});

describe('pane layout mutations', () => {
  const panes: Pane[] = ['a', 'b', 'c'].map((id, position) => ({
    ...mockPane,
    id,
    position,
    pinned: true,
  }));

  const setup = () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    queryClient.setQueryData(['panes', 'trigger', 'trig-1'], panes);
    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    const cached = () =>
      queryClient.getQueryData<Pane[]>(['panes', 'trigger', 'trig-1'])?.map((pane) => pane.id);
    return { wrapper, cached, queryClient };
  };

  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(paneRepository.listByTrigger).mockResolvedValue(panes);
  });

  it('reorders in one request and shows the new order before the server answers', async () => {
    const { wrapper, cached } = setup();
    let resolve: (value: Pane[]) => void = () => undefined;
    vi.mocked(paneRepository.reorder).mockReturnValue(new Promise((r) => (resolve = r)));
    const { result } = renderHook(() => useReorderPanes(), { wrapper });

    act(() => {
      result.current.mutate({ scopeType: 'trigger', scopeId: 'trig-1', ids: ['c', 'a', 'b'] });
    });

    await waitFor(() => expect(cached()).toEqual(['c', 'a', 'b']));
    expect(paneRepository.reorder).toHaveBeenCalledWith('trigger', 'trig-1', ['c', 'a', 'b']);
    await act(async () => resolve(panes));
  });

  it('puts the previous order back when the request fails', async () => {
    const { wrapper, cached } = setup();
    vi.mocked(paneRepository.reorder).mockRejectedValue(new Error('boom'));
    vi.mocked(paneRepository.listByTrigger).mockRejectedValue(new Error('offline'));
    const { result } = renderHook(() => useReorderPanes(), { wrapper });

    act(() => {
      result.current.mutate({ scopeType: 'trigger', scopeId: 'trig-1', ids: ['c', 'a', 'b'] });
    });

    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(cached()).toEqual(['a', 'b', 'c']);
  });

  it('switches the width optimistically and rolls back on error', async () => {
    const { wrapper, queryClient } = setup();
    const width = () =>
      queryClient.getQueryData<Pane[]>(['panes', 'trigger', 'trig-1'])?.find((p) => p.id === 'a')
        ?.width;
    let reject: (reason: Error) => void = () => undefined;
    vi.mocked(paneRepository.update).mockReturnValue(new Promise((_, r) => (reject = r)));
    vi.mocked(paneRepository.listByTrigger).mockRejectedValue(new Error('offline'));
    const { result } = renderHook(() => useSetPaneWidth(), { wrapper });

    act(() => {
      result.current.mutate({ id: 'a', width: 'full' });
    });

    await waitFor(() => expect(width()).toBe('full'));
    expect(paneRepository.update).toHaveBeenCalledWith('a', { width: 'full' });
    await act(async () => reject(new Error('boom')));
    await waitFor(() => expect(width()).toBe('half'));
  });
});
