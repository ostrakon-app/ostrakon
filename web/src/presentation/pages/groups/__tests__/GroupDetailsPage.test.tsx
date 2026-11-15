import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen } from '@testing-library/react';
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
  getStats: vi.fn(),
  fire: vi.fn(),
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
  eventRepository: { getStats: mocks.getStats },
}));

vi.mock('@/presentation/components/features/StatsChart', () => ({
  StatsChart: () => <div data-testid="stats-chart" />,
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

const renderPage = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={['/group/group-1']}>
        <Routes>
          <Route path="/group/:id" element={<GroupDetailsPage />} />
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
    mocks.getStats.mockImplementation((triggerId: string) =>
      Promise.resolve({
        triggerId,
        total: 0,
        from: 'now-24h',
        to: '',
        buckets: [{ time: bucketTime, count: triggerId === 'trigger-1' ? 9 : 6 }],
      }),
    );
  });

  it('renders the group header summary', async () => {
    renderPage();

    expect(screen.getByRole('heading', { name: 'Homelab' })).toBeInTheDocument();
    expect(await screen.findByText('2 triggers · 15 events today')).toBeInTheDocument();
    expect(screen.getByText('1,000')).toBeInTheDocument();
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
    expect(mocks.getStats.mock.calls.map(([triggerId]) => triggerId)).toEqual([
      'trigger-1',
      'trigger-2',
    ]);
  });

  it('fires an event for the selected trigger', async () => {
    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: 'Fire an event for nas-cron' }));

    expect(mocks.fire).toHaveBeenCalledWith('trigger-1', undefined, 'both');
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
});
