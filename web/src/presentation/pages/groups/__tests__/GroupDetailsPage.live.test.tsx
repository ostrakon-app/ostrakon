import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import '@/shared/i18n';
import type { Account } from '@/domain/entities/Account';
import type { Group } from '@/domain/entities/Group';
import type { SSEBatchEventData, SSEEventData } from '@/domain/entities/SSEEvent';
import type { Trigger } from '@/domain/entities/Trigger';
import { getClientId } from '@/infrastructure/api/clientId';
import { useAuthStore } from '@/presentation/stores/authStore';
import { useSSEStatusStore } from '@/presentation/stores/sseStatusStore';
import { useWorkspaceStore } from '@/presentation/stores/workspaceStore';
import { GroupDetailsPage } from '../GroupDetailsPage';

const mocks = vi.hoisted(() => ({
  allEvents: vi.fn(),
  getGroup: vi.fn(),
  getTriggers: vi.fn(),
  getGroupStats: vi.fn(),
  getScopedStats: vi.fn(),
}));

vi.mock('@/infrastructure/api/sseClient', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/infrastructure/api/sseClient')>();
  return { ...actual, createSSEClient: { ...actual.createSSEClient, allEvents: mocks.allEvents } };
});

vi.mock('@/infrastructure/api/groupApi', () => ({
  groupApi: {
    get: mocks.getGroup,
    getTriggers: mocks.getTriggers,
    getStats: mocks.getGroupStats,
  },
}));

vi.mock('@/infrastructure/repositories', () => ({
  eventRepository: { getScopedStats: mocks.getScopedStats },
}));

vi.mock('@/presentation/hooks/useBatchedTriggerEvent', () => ({
  useBatchedTriggerEvent: () => ({ trigger: vi.fn(), isSending: false, pendingCount: 0 }),
}));

vi.mock('@/presentation/hooks/useTenants', () => ({
  useTenants: () => ({ data: [], isLoading: false }),
}));

vi.mock('@/presentation/hooks/usePanes', () => ({
  usePanes: () => ({ data: [], isLoading: false }),
  useAccountPanes: () => ({ data: [], isLoading: false, isError: false }),
  useReorderPanes: () => ({ mutate: vi.fn() }),
  useSetPaneWidth: () => ({ mutate: vi.fn() }),
}));

vi.mock('../GroupEventsTab', () => ({ GroupEventsTab: () => null }));
vi.mock('../GroupExploreTab', () => ({ GroupExploreTab: () => null }));
vi.mock('@/presentation/components/features/StatsChart', () => ({
  StatsChart: ({ data }: { data: { bucket: string; count: number }[] }) => (
    <div data-testid="stats-chart">{data.reduce((sum, point) => sum + point.count, 0)}</div>
  ),
}));

const account: Account = {
  id: 'account-1',
  plan: 'free',
  limits: { maxTriggers: 5, rpm: 10, retention: '30d', isUnlimited: false },
  createdAt: '2026-01-01T00:00:00Z',
};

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

// Hourly bucket aligned on the grid, as the stats endpoint returns it.
const hour = new Date(Math.floor(Date.now() / 3_600_000) * 3_600_000).toISOString();
const nowIso = new Date().toISOString();

const batch = (triggerId: string, count: number, accountId = 'someone-else'): SSEBatchEventData => ({
  id: `batch-${triggerId}`,
  type: 'batch_event',
  trigger_id: triggerId,
  event_count: count,
  event_time: nowIso,
  source: { type: 'authenticated', account_id: accountId, auth_type: 'api_key' },
});

const single = (triggerId: string): SSEEventData => ({
  type: 'event',
  trigger_id: triggerId,
  event_time: nowIso,
  metadata: {},
  source: { type: 'authenticated', account_id: 'someone-else', auth_type: 'api_key' },
});

const fakeClient = { connect: vi.fn(), disconnect: vi.fn(), reconnect: vi.fn() };
const streamConfig = () => mocks.allEvents.mock.calls.at(-1)?.[0];

const renderPage = () =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={['/group/group-1']}>
        <Routes>
          <Route path="/group/:id" element={<GroupDetailsPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );

describe('GroupDetailsPage live updates', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useSSEStatusStore.getState().reset();
    useWorkspaceStore.getState().setActiveWorkspace('personal');
    useAuthStore.setState({
      accessToken: 'token',
      tokenExpiry: Date.now() + 3_600_000,
      account,
      _hasHydrated: true,
    });
    mocks.allEvents.mockReturnValue(fakeClient);
    mocks.getGroup.mockResolvedValue(group);
    mocks.getTriggers.mockResolvedValue([
      makeTrigger({ id: 'trigger-1', name: 'nas-cron', totalEvents: 600 }),
      makeTrigger({ id: 'trigger-2', name: 'pi-cron', totalEvents: 400 }),
    ]);
    mocks.getGroupStats.mockResolvedValue({
      groupId: 'group-1',
      from: '',
      to: '',
      total: 15,
      buckets: [{ time: hour, count: 15 }],
    });
    mocks.getScopedStats.mockResolvedValue({
      triggers: {
        'trigger-1': [{ time: hour, count: 9 }],
        'trigger-2': [{ time: hour, count: 6 }],
      },
      skippedTriggerIds: [],
      truncated: false,
    });
  });

  const waitForLoaded = async () => {
    await waitFor(() => expect(screen.getByText(/15 events today/)).toBeInTheDocument());
  };

  it('opens a single all-events stream for the group', async () => {
    renderPage();
    await waitForLoaded();

    expect(mocks.allEvents).toHaveBeenCalledTimes(1);
    expect(fakeClient.connect).toHaveBeenCalledTimes(1);
  });

  it('streams with the owner of an org group while another workspace is active', async () => {
    mocks.getGroup.mockResolvedValue({ ...group, ownerType: 'tenant', ownerId: 'tenant-7' });
    useWorkspaceStore.getState().setActiveWorkspace('personal');

    renderPage();
    await waitForLoaded();

    expect(streamConfig().owner).toBe('tenant:tenant-7');
  });

  it('streams with owner=personal for a personal group while an org workspace is active', async () => {
    useWorkspaceStore.getState().setActiveWorkspace('tenant-7');

    renderPage();
    await waitForLoaded();

    expect(streamConfig().owner).toBe('personal');
  });

  it('applies a batch of a group trigger to the total, today, chart and table', async () => {
    renderPage();
    await waitForLoaded();

    act(() => streamConfig().onBatchEvent(batch('trigger-1', 3)));

    await waitFor(() => expect(screen.getByText(/18 events today/)).toBeInTheDocument());
    expect(screen.getByText((1003).toLocaleString())).toBeInTheDocument();
    expect(screen.getByText((603).toLocaleString())).toBeInTheDocument();
    expect(screen.getByTestId('stats-chart')).toHaveTextContent('18');
  });

  it('applies a single event of a group trigger', async () => {
    renderPage();
    await waitForLoaded();

    act(() => streamConfig().onEvent(single('trigger-2')));

    await waitFor(() => expect(screen.getByText(/16 events today/)).toBeInTheDocument());
    expect(screen.getByText((1001).toLocaleString())).toBeInTheDocument();
  });

  it('ignores events of triggers outside the group', async () => {
    renderPage();
    await waitForLoaded();

    act(() => {
      streamConfig().onBatchEvent(batch('trigger-foreign', 5));
      streamConfig().onEvent(single('trigger-foreign'));
    });

    expect(screen.getByText(/15 events today/)).toBeInTheDocument();
    expect(screen.getByText((1000).toLocaleString())).toBeInTheDocument();
    expect(screen.getByTestId('stats-chart')).toHaveTextContent('15');
  });

  it('keeps a skipped trigger unavailable when a live event arrives for it', async () => {
    mocks.getScopedStats.mockResolvedValue({
      triggers: { 'trigger-1': [{ time: hour, count: 9 }] },
      skippedTriggerIds: ['trigger-2'],
      truncated: false,
    });
    renderPage();
    await waitFor(() => expect(screen.getByText(/— events today/)).toBeInTheDocument());

    act(() => streamConfig().onBatchEvent(batch('trigger-2', 4)));

    await waitFor(() => expect(screen.getByText((404).toLocaleString())).toBeInTheDocument());
    expect(screen.getByText(/— events today/)).toBeInTheDocument();
    expect(screen.getAllByLabelText('Stats unavailable for this trigger')).toHaveLength(1);
  });

  it('does not double count our own JWT events', async () => {
    renderPage();
    await waitForLoaded();

    act(() => {
      streamConfig().onBatchEvent({
        ...batch('trigger-1', 3, account.id),
        source: { type: 'authenticated', account_id: account.id, auth_type: 'jwt', client_id: getClientId() },
      });
    });

    expect(screen.getByText(/15 events today/)).toBeInTheDocument();
  });

  it('counts a JWT event of the same account emitted by another tab', async () => {
    renderPage();
    await waitForLoaded();

    act(() => {
      streamConfig().onBatchEvent({
        ...batch('trigger-1', 3, account.id),
        source: { type: 'authenticated', account_id: account.id, auth_type: 'jwt', client_id: 'other-tab-0001' },
      });
    });

    await waitFor(() => expect(screen.getByText(/18 events today/)).toBeInTheDocument());
  });
});
