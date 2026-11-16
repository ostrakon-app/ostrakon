import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import { toast } from 'sonner';
import { TriggerWithStats } from '@/domain/entities/Trigger';
import { eventApi } from '@/infrastructure/api/eventApi';
import { useBatchedTriggerEvent } from '../useBatchedTriggerEvent';
import { TRIGGERS_QUERY_KEY } from '../useTriggers';

vi.mock('@/infrastructure/api/eventApi', () => ({
  eventApi: {
    create: vi.fn(),
    createBatch: vi.fn(),
  },
}));

vi.mock('sonner', () => ({
  toast: { error: vi.fn(), warning: vi.fn() },
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

const createWrapper = (queryClient: QueryClient) =>
  function Wrapper({ children }: { children: React.ReactNode }) {
    return <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>;
  };

const newQueryClient = () =>
  new QueryClient({ defaultOptions: { queries: { retry: false } } });

const seedTrigger = (queryClient: QueryClient, count = 0, totalEvents = 0) => {
  const trigger = { id: 'trigger-1', count, totalEvents } as TriggerWithStats;
  queryClient.setQueryData<TriggerWithStats[]>(TRIGGERS_QUERY_KEY, [trigger]);
  queryClient.setQueryData<TriggerWithStats>(['trigger', 'trigger-1'], trigger);
  return trigger;
};

const readCount = (queryClient: QueryClient) =>
  queryClient.getQueryData<TriggerWithStats[]>(TRIGGERS_QUERY_KEY)?.[0]?.count;

const fireMany = (
  result: { current: ReturnType<typeof useBatchedTriggerEvent> },
  count: number,
  maxBatchSize: number | null = 10,
) => {
  for (let i = 0; i < count; i += 1) {
    result.current.trigger('trigger-1', undefined, 'both', maxBatchSize);
  }
};

describe('useBatchedTriggerEvent', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('sends N queued events in a single batch call', async () => {
    vi.mocked(eventApi.createBatch).mockImplementation(async (_id, events) => ({
      accepted: events.length,
      total: events.length,
    }));
    const queryClient = newQueryClient();
    seedTrigger(queryClient);

    const { result } = renderHook(() => useBatchedTriggerEvent(0), {
      wrapper: createWrapper(queryClient),
    });

    act(() => fireMany(result, 5, 10));

    await waitFor(() => expect(eventApi.createBatch).toHaveBeenCalledTimes(1));
    expect(eventApi.createBatch).toHaveBeenCalledWith(
      'trigger-1',
      Array.from({ length: 5 }, () => ({ metadata: undefined })),
    );
    expect(eventApi.create).not.toHaveBeenCalled();
  });

  it('splits a queue above max_batch_size into several batches', async () => {
    vi.mocked(eventApi.createBatch).mockImplementation(async (_id, events) => ({
      accepted: events.length,
      total: events.length,
    }));
    const queryClient = newQueryClient();
    seedTrigger(queryClient);

    const { result } = renderHook(() => useBatchedTriggerEvent(0), {
      wrapper: createWrapper(queryClient),
    });

    act(() => fireMany(result, 5, 3));

    await waitFor(() => expect(eventApi.createBatch).toHaveBeenCalledTimes(2));
    expect(eventApi.createBatch).toHaveBeenNthCalledWith(
      1,
      'trigger-1',
      Array.from({ length: 3 }, () => ({ metadata: undefined })),
    );
    expect(eventApi.createBatch).toHaveBeenNthCalledWith(
      2,
      'trigger-1',
      Array.from({ length: 2 }, () => ({ metadata: undefined })),
    );
  });

  it('counts each queued event exactly once when split across batches', async () => {
    vi.mocked(eventApi.createBatch).mockImplementation(async (_id, events) => ({
      accepted: events.length,
      total: events.length,
    }));
    const queryClient = newQueryClient();
    seedTrigger(queryClient, 0, 0);

    const { result } = renderHook(() => useBatchedTriggerEvent(0), {
      wrapper: createWrapper(queryClient),
    });

    act(() => fireMany(result, 5, 3));

    await waitFor(() => expect(eventApi.createBatch).toHaveBeenCalledTimes(2));
    expect(readCount(queryClient)).toBe(5);
    expect(queryClient.getQueryData<TriggerWithStats>(['trigger', 'trigger-1'])?.count).toBe(5);
    expect(queryClient.getQueryData<TriggerWithStats>(['trigger', 'trigger-1'])?.totalEvents).toBe(5);
  });

  it('rolls back the optimistic update on total failure', async () => {
    vi.mocked(eventApi.createBatch).mockRejectedValue(new Error('network down'));
    const queryClient = newQueryClient();
    seedTrigger(queryClient, 0, 0);

    const { result } = renderHook(() => useBatchedTriggerEvent(0), {
      wrapper: createWrapper(queryClient),
    });

    act(() => fireMany(result, 3, 10));

    await waitFor(() => expect(toast.error).toHaveBeenCalledWith('batch.sendFailed'));
    expect(readCount(queryClient)).toBe(0);
  });

  it('rolls back only unaccepted events on partial success', async () => {
    vi.mocked(eventApi.createBatch).mockImplementation(async () => ({
      accepted: 3,
      total: 5,
    }));
    const queryClient = newQueryClient();
    seedTrigger(queryClient, 0, 0);

    const { result } = renderHook(() => useBatchedTriggerEvent(0), {
      wrapper: createWrapper(queryClient),
    });

    act(() => fireMany(result, 5, 10));

    await waitFor(() => expect(toast.warning).toHaveBeenCalledWith('batch.partialSuccess'));
    expect(readCount(queryClient)).toBe(3);
  });

  it('sums accepted events across split chunks and rolls back only the rejected ones', async () => {
    vi.mocked(eventApi.createBatch).mockImplementation(async (_id, events) =>
      events.length === 3
        ? { accepted: 3, total: 3 }
        : { accepted: 1, total: 2 },
    );
    const queryClient = newQueryClient();
    seedTrigger(queryClient, 0, 0);

    const { result } = renderHook(() => useBatchedTriggerEvent(0), {
      wrapper: createWrapper(queryClient),
    });

    act(() => fireMany(result, 5, 3));

    await waitFor(() => expect(eventApi.createBatch).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(toast.warning).toHaveBeenCalledWith('batch.partialSuccess'));
    // 5 optimistic + accepted(3 + 1) = 4, one rejected event rolled back.
    expect(readCount(queryClient)).toBe(4);
  });
});
