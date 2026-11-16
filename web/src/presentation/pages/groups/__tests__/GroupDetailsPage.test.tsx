import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import '@/shared/i18n';
import type { Group } from '@/domain/entities/Group';
import type { Trigger } from '@/domain/entities/Trigger';
import { GroupDetailsPage } from '../GroupDetailsPage';

const mocks = vi.hoisted(() => ({
  useGroup: vi.fn(),
  useGroupStats: vi.fn(),
  useGroupTriggers: vi.fn(),
  getScopedStats: vi.fn(),
  getScopedEvents: vi.fn(),
  getScopedMetadataSchema: vi.fn(),
  getScopedMetadataFacets: vi.fn(),
  fire: vi.fn(),
  usePanes: vi.fn(),
  usePinnedPanes: vi.fn(),
  usePaneEvents: vi.fn(),
  createPane: vi.fn(),
  confirm: vi.fn(),
}));

vi.mock('@/presentation/hooks/useGroups', () => ({
  useGroup: mocks.useGroup,
  useGroupStats: mocks.useGroupStats,
  useGroupTriggers: mocks.useGroupTriggers,
}));

vi.mock('@/presentation/hooks/useBatchedTriggerEvent', () => ({
  useBatchedTriggerEvent: () => ({ trigger: mocks.fire, isSending: false, pendingCount: 0 }),
}));

vi.mock('@/infrastructure/repositories', () => ({
  eventRepository: {
    getScopedStats: mocks.getScopedStats,
    getScopedEvents: mocks.getScopedEvents,
    getScopedMetadataSchema: mocks.getScopedMetadataSchema,
    getScopedMetadataFacets: mocks.getScopedMetadataFacets,
  },
}));

vi.mock('@/presentation/hooks/useTenants', () => ({
  useTenants: () => ({ data: [{ id: 'tenant-1', name: 'Acme' }], isLoading: false }),
}));

vi.mock('@/presentation/hooks/usePanes', () => ({
  usePanes: mocks.usePanes,
  usePinnedPanes: mocks.usePinnedPanes,
  usePaneEvents: mocks.usePaneEvents,
  useCreatePane: () => ({ mutate: mocks.createPane, isPending: false }),
  useUpdatePane: () => ({ mutate: vi.fn(), isPending: false }),
  useDeletePane: () => ({ mutate: vi.fn(), isPending: false }),
  usePinPane: () => ({ mutate: vi.fn(), isPending: false }),
}));

vi.mock('@/presentation/hooks/useConfirm', () => ({
  useConfirm: () => ({ confirm: mocks.confirm }),
}));

// Live updates have their own test file; here the page is rendered without a stream.
vi.mock('@/presentation/hooks/useGroupLiveEvents', () => ({ useGroupLiveEvents: vi.fn() }));

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

vi.mock('@/presentation/components/features/GeoStatsMap', () => ({
  GeoStatsMap: () => <div data-testid="geo-stats-map" />,
}));

vi.mock('@/presentation/components/features/PaneChart', () => ({
  PaneChart: () => <div data-testid="pane-chart" />,
}));

vi.mock('@/presentation/components/features/StatsChart', () => ({
  StatsChart: ({ data, chartType }: { data: unknown[]; chartType: string }) => (
    <div data-testid="stats-chart" data-points={data.length} data-type={chartType} />
  ),
}));

const group: Group = {
  id: 'group-1',
  name: 'Homelab',
  color: '#22c55e',
  icon: 'server',
  ownerType: 'account',
  ownerId: 'account-1',
  triggerCount: 2,
  totalEvents: 1000,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

const makeTrigger = (overrides: Partial<Trigger>): Trigger => ({
  id: 'trigger-1',
  name: 'nas-cron',
  slug: null,
  color: '#22c55e',
  tags: [],
  accountId: 'account-1',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'both',
  maxBatchSize: null,
  totalEvents: 600,
  groupId: 'group-1',
  ...overrides,
});

const bucketTime = new Date().toISOString();

const renderPage = (initialEntry = '/group/group-1') =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[initialEntry]}>
        <Routes>
          <Route path="/group/:id" element={<GroupDetailsPage />} />
          <Route path="/group/:id/settings" element={<div data-testid="group-settings-page" />} />
          <Route path="/trigger/:id" element={<div data-testid="trigger-page" />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );

describe('GroupDetailsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.useGroup.mockReturnValue({ data: group, isLoading: false });
    mocks.useGroupStats.mockReturnValue({ data: { buckets: [] }, isLoading: false });
    mocks.useGroupTriggers.mockReturnValue({
      data: [
        makeTrigger({ id: 'trigger-1', name: 'nas-cron', totalEvents: 600 }),
        makeTrigger({ id: 'trigger-2', name: 'pi-cron', totalEvents: 400 }),
        makeTrigger({
          id: 'trigger-foreign',
          name: 'other-group',
          groupId: 'group-2',
          totalEvents: 500,
        }),
      ],
      isLoading: false,
    });
    mocks.getScopedStats.mockResolvedValue({
      triggers: {
        'trigger-1': [{ time: bucketTime, count: 9 }],
        'trigger-2': [{ time: bucketTime, count: 6 }],
      },
      skippedTriggerIds: [],
      truncated: false,
    });
    mocks.getScopedEvents.mockImplementation(() =>
      Promise.resolve({
        events: ['trigger-1', 'trigger-2'].map((triggerId) => ({
          triggerId,
          time: bucketTime,
          metadata: { env: 'prod' },
        })),
        nextCursor: null,
        hasMore: false,
        skippedTriggerIds: [],
        truncated: false,
      }),
    );
    mocks.getScopedMetadataSchema.mockResolvedValue({
      fields: { env: 'string' },
      totalEventsAnalyzed: 2,
      skippedTriggerIds: [],
      truncated: false,
    });
    mocks.getScopedMetadataFacets.mockResolvedValue({
      field: 'env',
      totalEvents: 2,
      present: 2,
      top: [{ value: 'prod', count: 2 }],
      min: null,
      max: null,
      skippedTriggerIds: [],
      truncated: false,
    });
    mocks.usePanes.mockReturnValue({ data: [], isLoading: false });
    mocks.usePinnedPanes.mockReturnValue({ data: [], isLoading: false, isError: false });
    mocks.usePaneEvents.mockReturnValue({ events: [], isLoading: false, isSampled: false });
    mocks.confirm.mockResolvedValue(true);
  });

  it('renders the group header summary', async () => {
    renderPage();

    expect(screen.getByRole('heading', { name: 'Homelab' })).toBeInTheDocument();
    expect(await screen.findByText('2 triggers · 15 events today')).toBeInTheDocument();
    expect(screen.getByText('1,000')).toBeInTheDocument();
  });

  it('has no Locations card: the map comes from the default pane', async () => {
    renderPage();

    expect(await screen.findByText('2 triggers · 15 events today')).toBeInTheDocument();
    expect(screen.queryByTestId('geo-stats-map')).not.toBeInTheDocument();
  });

  it('shows each trigger share of the group 24h total', async () => {
    renderPage();

    expect(await screen.findByText('60%')).toBeInTheDocument();
    expect(screen.getByText('40%')).toBeInTheDocument();
    expect(screen.getByText('600')).toBeInTheDocument();
    expect(screen.getByText('400')).toBeInTheDocument();
  });

  it('ignores triggers that belong to another group', async () => {
    renderPage();

    expect(await screen.findByText('nas-cron')).toBeInTheDocument();
    expect(screen.queryByText('other-group')).not.toBeInTheDocument();
  });

  it('loads the stats of the group triggers with one group-scoped request', async () => {
    renderPage();

    expect(await screen.findByText('nas-cron')).toBeInTheDocument();
    expect(mocks.getScopedStats).toHaveBeenCalledTimes(1);
    expect(mocks.getScopedStats).toHaveBeenCalledWith(
      { groupId: 'group-1' },
      { from: 'now-24h', interval: '1h' },
    );
  });

  it('flags a skipped trigger as unavailable instead of drawing 0 events', async () => {
    mocks.getScopedStats.mockResolvedValue({
      triggers: { 'trigger-1': [{ time: bucketTime, count: 9 }] },
      skippedTriggerIds: ['trigger-2'],
      truncated: false,
    });
    renderPage();

    expect(await screen.findByText('2 triggers · — events today')).toBeInTheDocument();
    expect(screen.getAllByLabelText('Stats unavailable for this trigger')).toHaveLength(1);
  });

  it('shows a visible error with a retry when the stats request fails', async () => {
    mocks.getScopedStats.mockRejectedValueOnce(new Error('boom'));
    renderPage();

    expect(await screen.findByRole('alert')).toHaveTextContent('Could not load the stats of the triggers.');
    expect(screen.getAllByLabelText('Stats unavailable for this trigger')).toHaveLength(2);

    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));

    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument());
    expect(mocks.getScopedStats).toHaveBeenCalledTimes(2);
  });

  it('fires an event for the selected trigger', async () => {
    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: 'Fire an event for nas-cron' }));

    expect(mocks.fire).toHaveBeenCalledWith('trigger-1', undefined, 'both');
  });

  it('interpolates the trigger name in the fire tooltip', async () => {
    renderPage();

    const fireButton = await screen.findByRole('button', { name: 'Fire an event for nas-cron' });
    expect(fireButton).toHaveAttribute('title', 'Fire an event for nas-cron');
  });

  it('keeps Enter on the Fire button from activating the row', async () => {
    renderPage();

    const fireButton = await screen.findByRole('button', {
      name: 'Fire an event for nas-cron',
    });
    fireEvent.keyDown(fireButton, { key: 'Enter' });
    expect(screen.queryByTestId('trigger-page')).not.toBeInTheDocument();

    const row = fireButton.closest('tr');
    expect(row).not.toBeNull();
    fireEvent.keyDown(row as HTMLTableRowElement, { key: 'Enter' });
    expect(await screen.findByTestId('trigger-page')).toBeInTheDocument();
  });

  it('renders the four design tabs', () => {
    renderPage();

    expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual([
      'Overview',
      'Events',
      'Explore',
      'Settings',
    ]);
  });

  it('renders the panes section with a link to the group Explore tab', () => {
    renderPage();

    expect(screen.getByText('Panes')).toBeInTheDocument();
    expect(screen.getByText('Charts you pinned from Explore')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: '+ New pane in Explore' })).toHaveAttribute(
      'href',
      '/group/group-1?tab=explore',
    );
    expect(screen.getByRole('link', { name: /No panes yet/ })).toHaveAttribute(
      'href',
      '/group/group-1?tab=explore',
    );
  });

  it('titles the chart with the range and spells out its params', () => {
    renderPage();

    expect(screen.getByText('Combined events per 24h')).toBeInTheDocument();
    expect(screen.getByText('now-24h · 1h')).toBeInTheDocument();
  });

  it('zero-fills the chart window so one bucket is not a full-width bar', async () => {
    // Backend buckets land on the hourly grid, so align the fixture to it.
    const alignedBucket = new Date(Math.floor(Date.now() / 3_600_000) * 3_600_000).toISOString();
    mocks.useGroupStats.mockReturnValue({
      data: { buckets: [{ time: alignedBucket, count: 3 }] },
      isLoading: false,
    });

    renderPage();

    expect(await screen.findByTestId('stats-chart')).toHaveAttribute('data-points', '24');
  });

  it('lets the user pick the bucket interval explicitly', () => {
    renderPage();

    const interval = screen.getByRole('combobox', { name: 'Interval' });
    expect(interval).toHaveTextContent('1h');

    fireEvent.click(interval);
    fireEvent.click(screen.getByRole('option', { name: '6h' }));

    const calls = mocks.useGroupStats.mock.calls;
    expect(calls[calls.length - 1]?.[1]).toMatchObject({ interval: '6h' });
  });

  it('marks tenant-owned triggers with the owner badge', async () => {
    mocks.useGroupTriggers.mockReturnValue({
      data: [
        makeTrigger({
          id: 'trigger-1',
          name: 'nas-cron',
          ownerType: 'tenant',
          ownerId: 'tenant-1',
        }),
      ],
      isLoading: false,
    });

    renderPage();

    expect(await screen.findByText('Organization · Acme')).toBeInTheDocument();
  });

  it('opens the group event explorer from the Events tab', async () => {
    renderPage();

    fireEvent.click(screen.getByRole('tab', { name: 'Events' }));

    await waitFor(() => expect(mocks.getScopedEvents).toHaveBeenCalledTimes(1));
    expect(mocks.getScopedEvents.mock.calls[0][0]).toEqual({ groupId: 'group-1' });
    expect((await screen.findAllByText('2 events loaded')).length).toBeGreaterThan(0);
  });

  it('saves an Explore pane scoped to the group', async () => {
    renderPage();

    fireEvent.click(screen.getByRole('tab', { name: 'Explore' }));

    fireEvent.click(await screen.findByRole('button', { name: 'Save pane' }));

    expect(mocks.createPane).toHaveBeenCalledWith(
      expect.objectContaining({ scopeType: 'group', scopeId: 'group-1' }),
      expect.anything(),
    );
  });
});
