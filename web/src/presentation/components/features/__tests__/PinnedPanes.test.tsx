import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import type { Pane } from '@/domain/entities/Pane';
import { PinnedPanes } from '../PinnedPanes';

const mocks = vi.hoisted(() => ({
  usePinnedPanes: vi.fn(),
  usePanes: vi.fn(),
  navigate: vi.fn(),
  pinMutate: vi.fn(),
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock('react-router-dom', () => ({
  useNavigate: () => mocks.navigate,
}));

vi.mock('@/presentation/hooks/usePanes', () => ({
  usePinnedPanes: mocks.usePinnedPanes,
  usePanes: mocks.usePanes,
  usePinPane: () => ({ mutate: mocks.pinMutate }),
}));

vi.mock('@/presentation/components/features/PaneChart', () => ({
  PaneChart: ({
    scope,
    config,
    pageWindow,
  }: {
    scope?: { type: string; id: string };
    config: { range?: string };
    pageWindow?: { from: string };
  }) => (
    <div
      data-testid="pane-chart"
      data-scope={scope ? `${scope.type}:${scope.id}` : ''}
      data-range={config.range ?? ''}
      data-from={pageWindow?.from ?? ''}
    />
  ),
}));

vi.mock('@/presentation/components/ui', () => ({
  Badge: ({ children }: { children: React.ReactNode }) => <span>{children}</span>,
  Skeleton: () => <div data-testid="skeleton" />,
}));

const triggerPane: Pane = {
  id: 'pane-1',
  accountId: 'acc-1',
  scopeType: 'trigger',
  scopeId: 'trigger-1',
  name: 'Hourly activity',
  config: { viz: 'bars', dimension: 'hour', range: '24h', interval: '1h' },
  pinned: true,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

const otherTriggerPane: Pane = {
  ...triggerPane,
  id: 'pane-3',
  scopeId: 'trigger-2',
  name: 'Other trigger activity',
};

const groupPane: Pane = {
  ...triggerPane,
  id: 'pane-2',
  scopeType: 'group',
  scopeId: 'group-1',
  name: 'Group activity',
};

beforeEach(() => {
  vi.clearAllMocks();
});

describe('PinnedPanes', () => {
  it('renders skeletons while loading', () => {
    mocks.usePinnedPanes.mockReturnValue({ isLoading: true, data: undefined });

    render(<PinnedPanes />);

    expect(screen.getAllByTestId('skeleton')).toHaveLength(2);
  });

  it('renders the error message', () => {
    mocks.usePinnedPanes.mockReturnValue({ isLoading: false, isError: true });

    render(<PinnedPanes />);

    expect(screen.getByText('pinned.error')).toBeInTheDocument();
  });

  it('renders the empty state when nothing is pinned', () => {
    mocks.usePinnedPanes.mockReturnValue({ isLoading: false, data: [] });

    render(<PinnedPanes />);

    expect(screen.getByText('pinned.emptyTitle')).toBeInTheDocument();
  });

  it('renders a pinned trigger pane with an open link', () => {
    mocks.usePinnedPanes.mockReturnValue({ isLoading: false, data: [triggerPane] });

    render(<PinnedPanes />);

    expect(screen.getByText('Hourly activity')).toBeInTheDocument();
    expect(screen.getByTestId('pane-chart')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /pinned.open/ }));
    expect(mocks.navigate).toHaveBeenCalledWith('/trigger/trigger-1?tab=explore');
  });

  it('edits a map pane in Explore with its id and spans the full grid width', () => {
    const mapPane: Pane = {
      ...triggerPane,
      id: 'pane-map',
      name: 'Map pane',
      config: { viz: 'map', dimension: '@country', range: '7d', interval: '1d' },
    };
    mocks.usePinnedPanes.mockReturnValue({ isLoading: false, data: [mapPane] });

    render(<PinnedPanes />);

    expect(screen.getByText('triggers:explore.map.subtitle')).toBeInTheDocument();
    expect(screen.getByText('Map pane').closest('section')).toHaveClass('col-span-full');
    fireEvent.click(screen.getByRole('button', { name: 'pinned.edit' }));
    expect(mocks.navigate).toHaveBeenCalledWith('/trigger/trigger-1?tab=explore&pane=pane-map');
  });

  it('flags an explicit range as fixed and shows none for a pane that follows the page', () => {
    const follower: Pane = {
      ...otherTriggerPane,
      config: { viz: 'bars', dimension: 'hour', interval: '1h' },
    };
    mocks.usePinnedPanes.mockReturnValue({ isLoading: false, data: [triggerPane, follower] });

    render(<PinnedPanes pageWindow={{ from: 'now-168h' }} pageRangeLabel="7d" />);

    expect(screen.getAllByText('pinned.fixed')).toHaveLength(1);
    const charts = screen.getAllByTestId('pane-chart');
    expect(charts[0]).toHaveAttribute('data-range', '24h');
    expect(charts[1]).toHaveAttribute('data-from', 'now-168h');
  });

  it('removes a pane from the Overview by unpinning it', () => {
    mocks.usePinnedPanes.mockReturnValue({ isLoading: false, data: [triggerPane] });

    render(<PinnedPanes />);
    fireEvent.click(screen.getByRole('button', { name: 'pinned.remove' }));

    expect(mocks.pinMutate).toHaveBeenCalledWith({ id: 'pane-1', pinned: false });
  });

  it('does not show a dead-end open link for a group pane', () => {
    mocks.usePinnedPanes.mockReturnValue({ isLoading: false, data: [groupPane] });

    render(<PinnedPanes />);

    expect(screen.getByText('Group activity')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /pinned.open/ })).not.toBeInTheDocument();
  });

  it('never flags a group pane as sampled: its chart reads the exact aggregation of the group', () => {
    mocks.usePinnedPanes.mockReturnValue({ isLoading: false, data: [groupPane] });

    render(<PinnedPanes />);

    expect(screen.queryByText('pinned.sampled')).not.toBeInTheDocument();
    expect(screen.getByTestId('pane-chart')).toHaveAttribute('data-scope', 'group:group-1');
  });

  it('shows the scope badge by default', () => {
    mocks.usePinnedPanes.mockReturnValue({ isLoading: false, data: [triggerPane] });

    render(<PinnedPanes />);

    expect(screen.getByText('pinned.scopeTrigger')).toBeInTheDocument();
  });

  it('hides the scope badge when asked', () => {
    mocks.usePinnedPanes.mockReturnValue({ isLoading: false, data: [triggerPane] });

    render(<PinnedPanes showScopeBadge={false} />);

    expect(screen.queryByText('pinned.scopeTrigger')).not.toBeInTheDocument();
  });

  it('reads the scope pane list, pinned panes only, when a scope is given', () => {
    mocks.usePinnedPanes.mockReturnValue({ isLoading: false, data: [] });
    mocks.usePanes.mockReturnValue({
      isLoading: false,
      data: [triggerPane, { ...triggerPane, id: 'pane-9', name: 'Unpinned', pinned: false }],
    });

    render(<PinnedPanes filter={{ scopeType: 'trigger', scopeId: 'trigger-1' }} />);

    expect(mocks.usePanes).toHaveBeenCalledWith('trigger', 'trigger-1');
    expect(mocks.usePinnedPanes).toHaveBeenCalledWith({ enabled: false });
    expect(screen.getByText('Hourly activity')).toBeInTheDocument();
    expect(screen.queryByText('Unpinned')).not.toBeInTheDocument();
  });

  it('keeps the account-wide pinned list without a scope', () => {
    mocks.usePinnedPanes.mockReturnValue({
      isLoading: false,
      data: [triggerPane, otherTriggerPane, groupPane],
    });

    render(<PinnedPanes />);

    expect(mocks.usePinnedPanes).toHaveBeenCalledWith({ enabled: true });
    expect(screen.getByText('Other trigger activity')).toBeInTheDocument();
    expect(screen.getByText('Group activity')).toBeInTheDocument();
  });
});
