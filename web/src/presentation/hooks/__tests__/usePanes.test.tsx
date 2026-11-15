import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import type { Pane } from '@/domain/entities/Pane';
import { paneRepository } from '@/infrastructure/repositories';
import {
  useCreatePane,
  useDeletePane,
  usePanes,
  usePinPane,
  usePinnedPanes,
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
