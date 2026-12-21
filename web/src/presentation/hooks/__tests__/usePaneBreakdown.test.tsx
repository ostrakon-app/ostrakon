import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import type { PaneConfig } from '@/domain/entities/Pane';
import { eventRepository, publicTriggerRepository } from '@/infrastructure/repositories';
import { paneBreakdownParams, usePaneBreakdown, usePublicPaneBreakdown } from '../usePanes';

vi.mock('@/infrastructure/repositories', () => ({
  paneRepository: {},
  publicTriggerRepository: { getPaneData: vi.fn() },
  eventRepository: {
    getScopedBreakdown: vi.fn(),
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

const config = (overrides: Partial<PaneConfig> = {}): PaneConfig => ({
  viz: 'bars',
  dimension: 'hour',
  range: '7d',
  interval: '1h',
  ...overrides,
});

const breakdown = {
  dimension: 'hour',
  cross: null,
  total: 120,
  buckets: [{ key: '9', count: 120 }],
  pairs: [],
  skippedTriggerIds: [],
  truncated: false,
};

describe('usePaneBreakdown', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('reads a group pane with one group-scoped aggregation, never the raw events', async () => {
    vi.mocked(eventRepository.getScopedBreakdown).mockResolvedValue(breakdown);

    const { result } = renderHook(() => usePaneBreakdown({ type: 'group', id: 'g1' }, config()), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.breakdown).toEqual(breakdown));
    expect(eventRepository.getScopedBreakdown).toHaveBeenCalledTimes(1);
    expect(eventRepository.getScopedBreakdown).toHaveBeenCalledWith(
      { groupId: 'g1' },
      expect.objectContaining({ dimension: 'hour', from: 'now-168h' }),
    );
    expect(eventRepository.getScopedEvents).not.toHaveBeenCalled();
    expect(eventRepository.getEvents).not.toHaveBeenCalled();
  });

  it('reads a trigger pane through the same endpoint', async () => {
    vi.mocked(eventRepository.getScopedBreakdown).mockResolvedValue(breakdown);

    const { result } = renderHook(
      () => usePaneBreakdown({ type: 'trigger', id: 't1' }, config({ filters: { env: 'prod' } })),
      { wrapper: createWrapper() },
    );

    await waitFor(() => expect(result.current.breakdown).toEqual(breakdown));
    expect(eventRepository.getScopedBreakdown).toHaveBeenCalledWith(
      { triggerIds: ['t1'] },
      expect.objectContaining({ filter: JSON.stringify({ env: 'prod' }) }),
    );
    expect(eventRepository.getEvents).not.toHaveBeenCalled();
  });

  it('loads nothing for the map, which reads the geo endpoint', () => {
    renderHook(() => usePaneBreakdown({ type: 'group', id: 'g1' }, config({ viz: 'map' })), {
      wrapper: createWrapper(),
    });

    expect(eventRepository.getScopedBreakdown).not.toHaveBeenCalled();
  });

  it('loads nothing without a scope', () => {
    renderHook(() => usePaneBreakdown(undefined, config()), { wrapper: createWrapper() });

    expect(eventRepository.getScopedBreakdown).not.toHaveBeenCalled();
  });
});

describe('paneBreakdownParams', () => {
  it('asks weekday x hour for the punch card, whatever the dimension', () => {
    expect(
      paneBreakdownParams(config({ viz: 'punchcard', dimension: 'env' }), 'Europe/Paris'),
    ).toMatchObject({ dimension: 'weekday', cross: 'hour', tz: 'Europe/Paris' });
  });

  it('crosses only for the heatmap and the stack', () => {
    expect(
      paneBreakdownParams(config({ viz: 'heatmap', dimension: 'env', cross: 'region' })),
    ).toMatchObject({ dimension: 'env', cross: 'region' });
    expect(
      paneBreakdownParams(config({ viz: 'bars', dimension: 'env', cross: 'region' })).cross,
    ).toBeUndefined();
  });

  it('sends the measure of the pane, for every kind of breakdown (BEC-312)', () => {
    const measure = 'sum:cost_usd';
    expect(paneBreakdownParams(config({ dimension: 'ticket', measure })).measure).toBe(measure);
    expect(
      paneBreakdownParams(config({ viz: 'heatmap', dimension: 'ticket', cross: 'session', measure }))
        .measure,
    ).toBe(measure);
    expect(paneBreakdownParams(config({ viz: 'punchcard', measure })).measure).toBe(measure);
    expect(paneBreakdownParams(config({ dimension: 'ticket' })).measure).toBeUndefined();
  });

  it('keeps the @country alias and ignores empty filters', () => {
    const params = paneBreakdownParams(config({ viz: 'donut', dimension: '@country', filters: {} }));
    expect(params.dimension).toBe('@country');
    expect(params.filter).toBeUndefined();
  });
});

describe('paneBreakdownParams range resolution', () => {
  const legacyFollow = config({ range: undefined });

  it('follows the page window when the pane has no range of its own', () => {
    expect(paneBreakdownParams(legacyFollow, undefined, { from: 'now-720h' })).toMatchObject({
      from: 'now-720h',
    });
    expect(paneBreakdownParams(legacyFollow, undefined, { from: 'a', to: 'b' })).toMatchObject({
      from: 'a',
      to: 'b',
    });
  });

  it('keeps its own range over the page window', () => {
    const params = paneBreakdownParams(config({ range: '7d' }), undefined, {
      from: 'a',
      to: 'b',
    });
    expect(params.from).toBe('now-168h');
    expect(params.to).toBeUndefined();
  });

  it('falls back to 24h when there is no page window (dashboard)', () => {
    expect(paneBreakdownParams(legacyFollow).from).toBe('now-24h');
  });
});

describe('usePublicPaneBreakdown', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('reads /public/panes/:id/data with the window of the pane, never the signed-in breakdown', async () => {
    vi.mocked(publicTriggerRepository.getPaneData).mockResolvedValue(breakdown);

    const { result } = renderHook(() => usePublicPaneBreakdown('pane-1', config()), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.breakdown).toEqual(breakdown));
    expect(publicTriggerRepository.getPaneData).toHaveBeenCalledWith(
      'pane-1',
      expect.objectContaining({ from: 'now-168h' }),
    );
    expect(eventRepository.getScopedBreakdown).not.toHaveBeenCalled();
  });

  it('falls back to the page window when the pane has no range', async () => {
    vi.mocked(publicTriggerRepository.getPaneData).mockResolvedValue(breakdown);

    renderHook(
      () => usePublicPaneBreakdown('pane-1', config({ range: undefined }), { from: 'now-24h' }),
      { wrapper: createWrapper() },
    );

    await waitFor(() =>
      expect(publicTriggerRepository.getPaneData).toHaveBeenCalledWith(
        'pane-1',
        expect.objectContaining({ from: 'now-24h' }),
      ),
    );
  });

  it('does not call the endpoint for a map pane or without a pane id', () => {
    renderHook(() => usePublicPaneBreakdown('pane-1', config({ viz: 'map' })), {
      wrapper: createWrapper(),
    });
    renderHook(() => usePublicPaneBreakdown(undefined, config()), { wrapper: createWrapper() });

    expect(publicTriggerRepository.getPaneData).not.toHaveBeenCalled();
  });

  it('exposes a non-429 error and does not retry it', async () => {
    const failure = Object.assign(new Error('Bad window'), { status: 400 });
    vi.mocked(publicTriggerRepository.getPaneData).mockRejectedValue(failure);
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: 3, retryDelay: 0 } } });
    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );

    const { result } = renderHook(() => usePublicPaneBreakdown('pane-1', config()), { wrapper });

    await waitFor(() => expect(result.current.error).toBe(failure));
    expect(publicTriggerRepository.getPaneData).toHaveBeenCalledTimes(1);
  });

  it('retries a 429 with a backoff, then resolves', async () => {
    const limited = Object.assign(new Error('Too many'), { status: 429 });
    vi.mocked(publicTriggerRepository.getPaneData)
      .mockRejectedValueOnce(limited)
      .mockResolvedValueOnce(breakdown);

    const { result } = renderHook(() => usePublicPaneBreakdown('pane-1', config()), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.breakdown).toEqual(breakdown), { timeout: 5000 });
    expect(result.current.error).toBeNull();
    expect(publicTriggerRepository.getPaneData).toHaveBeenCalledTimes(2);
  });

  it('keeps at most 2 public pane reads in flight and resolves them all', async () => {
    let inFlight = 0;
    let maxInFlight = 0;
    vi.mocked(publicTriggerRepository.getPaneData).mockImplementation(async () => {
      inFlight += 1;
      maxInFlight = Math.max(maxInFlight, inFlight);
      await new Promise((resolve) => setTimeout(resolve, 30));
      inFlight -= 1;
      return breakdown;
    });
    const wrapper = createWrapper();

    const { result } = renderHook(
      () => ['pane-1', 'pane-2', 'pane-3', 'pane-4'].map((id) => usePublicPaneBreakdown(id, config())),
      { wrapper },
    );

    await waitFor(() => expect(result.current.every((pane) => pane.breakdown)).toBe(true));
    expect(publicTriggerRepository.getPaneData).toHaveBeenCalledTimes(4);
    expect(maxInFlight).toBe(2);
  });
});
