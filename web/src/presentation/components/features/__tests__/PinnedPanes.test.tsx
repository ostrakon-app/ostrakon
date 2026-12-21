import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import type { Pane } from '@/domain/entities/Pane';
import { PinnedPanes } from '../PinnedPanes';

const mocks = vi.hoisted(() => ({
  useAccountPanes: vi.fn(),
  usePanes: vi.fn(),
  navigate: vi.fn(),
  deleteMutate: vi.fn(),
  confirm: vi.fn(),
  reorderMutate: vi.fn(),
  widthMutate: vi.fn(),
  dragEnd: undefined as undefined | ((event: unknown) => void),
}));

// Capture the drag-end handler: jsdom has no layout to drive a real pointer drag.
vi.mock('@dnd-kit/core', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@dnd-kit/core')>();
  return {
    ...actual,
    DndContext: ({
      onDragEnd,
      children,
    }: {
      onDragEnd: (event: unknown) => void;
      children: React.ReactNode;
    }) => {
      mocks.dragEnd = onDragEnd;
      return <>{children}</>;
    },
  };
});

vi.mock('@/presentation/hooks/useConfirm', () => ({
  useConfirm: () => ({ confirm: mocks.confirm }),
}));

vi.mock('sonner', () => ({ toast: { error: vi.fn(), success: vi.fn() } }));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock('react-router-dom', () => ({
  useNavigate: () => mocks.navigate,
}));

vi.mock('@/presentation/hooks/usePanes', () => ({
  useAccountPanes: mocks.useAccountPanes,
  usePanes: mocks.usePanes,
  useDeletePane: () => ({ mutate: mocks.deleteMutate }),
  useReorderPanes: () => ({ mutate: mocks.reorderMutate }),
  useSetPaneWidth: () => ({ mutate: mocks.widthMutate }),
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
  position: 0,
  width: 'half',
  public: false,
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
    mocks.useAccountPanes.mockReturnValue({ isLoading: true, data: undefined });

    render(<PinnedPanes />);

    expect(screen.getAllByTestId('skeleton')).toHaveLength(2);
  });

  it('renders the error message', () => {
    mocks.useAccountPanes.mockReturnValue({ isLoading: false, isError: true });

    render(<PinnedPanes />);

    expect(screen.getByText('pinned.error')).toBeInTheDocument();
  });

  it('renders the empty state when nothing is pinned', () => {
    mocks.useAccountPanes.mockReturnValue({ isLoading: false, data: [] });

    render(<PinnedPanes />);

    expect(screen.getByText('pinned.emptyTitle')).toBeInTheDocument();
  });

  it('renders a pinned trigger pane with an open link', () => {
    mocks.useAccountPanes.mockReturnValue({ isLoading: false, data: [triggerPane] });

    render(<PinnedPanes />);

    expect(screen.getByText('Hourly activity')).toBeInTheDocument();
    expect(screen.getByTestId('pane-chart')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /pinned.open/ }));
    expect(mocks.navigate).toHaveBeenCalledWith('/trigger/trigger-1?tab=explore&pane=pane-1');
  });

  it('edits a map pane in Explore with its id and spans the full grid width', () => {
    const mapPane: Pane = {
      ...triggerPane,
      id: 'pane-map',
      name: 'Map pane',
      width: 'full',
      config: { viz: 'map', dimension: '@country', range: '7d', interval: '1d' },
    };
    mocks.useAccountPanes.mockReturnValue({ isLoading: false, data: [mapPane] });

    render(<PinnedPanes />);

    expect(screen.getByText('triggers:explore.map.subtitle')).toBeInTheDocument();
    expect(screen.getByText('Map pane').closest('section')).toHaveClass('sm:col-span-2');
    fireEvent.click(screen.getByRole('button', { name: 'pinned.edit' }));
    expect(mocks.navigate).toHaveBeenCalledWith('/trigger/trigger-1?tab=explore&pane=pane-map');
  });

  it('flags an explicit range as fixed and shows none for a pane that follows the page', () => {
    const follower: Pane = {
      ...otherTriggerPane,
      config: { viz: 'bars', dimension: 'hour', interval: '1h' },
    };
    mocks.useAccountPanes.mockReturnValue({ isLoading: false, data: [triggerPane, follower] });

    render(<PinnedPanes pageWindow={{ from: 'now-168h' }} pageRangeLabel="7d" />);

    expect(screen.getAllByText('pinned.fixed')).toHaveLength(1);
    const charts = screen.getAllByTestId('pane-chart');
    expect(charts[0]).toHaveAttribute('data-range', '24h');
    expect(charts[1]).toHaveAttribute('data-from', 'now-168h');
  });

  it('deletes a pane from the Overview after confirmation, without unpinning it', async () => {
    mocks.confirm.mockResolvedValue(true);
    mocks.useAccountPanes.mockReturnValue({ isLoading: false, data: [triggerPane] });

    render(<PinnedPanes />);
    fireEvent.click(screen.getByRole('button', { name: 'pinned.remove' }));

    await waitFor(() =>
      expect(mocks.deleteMutate).toHaveBeenCalledWith('pane-1', expect.anything()),
    );
    expect(mocks.confirm).toHaveBeenCalledTimes(1);
  });

  it('keeps the pane when the delete confirmation is cancelled', async () => {
    mocks.confirm.mockResolvedValue(false);
    mocks.useAccountPanes.mockReturnValue({ isLoading: false, data: [triggerPane] });

    render(<PinnedPanes />);
    fireEvent.click(screen.getByRole('button', { name: 'pinned.remove' }));

    await waitFor(() => expect(mocks.confirm).toHaveBeenCalledTimes(1));
    expect(mocks.deleteMutate).not.toHaveBeenCalled();
  });

  it('does not show a dead-end open link for a group pane', () => {
    mocks.useAccountPanes.mockReturnValue({ isLoading: false, data: [groupPane] });

    render(<PinnedPanes />);

    expect(screen.getByText('Group activity')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /pinned.open/ })).not.toBeInTheDocument();
  });

  it('never flags a group pane as sampled: its chart reads the exact aggregation of the group', () => {
    mocks.useAccountPanes.mockReturnValue({ isLoading: false, data: [groupPane] });

    render(<PinnedPanes />);

    expect(screen.queryByText('pinned.sampled')).not.toBeInTheDocument();
    expect(screen.getByTestId('pane-chart')).toHaveAttribute('data-scope', 'group:group-1');
  });

  it('shows the scope badge by default', () => {
    mocks.useAccountPanes.mockReturnValue({ isLoading: false, data: [triggerPane] });

    render(<PinnedPanes />);

    expect(screen.getByText('pinned.scopeTrigger')).toBeInTheDocument();
  });

  it('hides the scope badge when asked', () => {
    mocks.useAccountPanes.mockReturnValue({ isLoading: false, data: [triggerPane] });

    render(<PinnedPanes showScopeBadge={false} />);

    expect(screen.queryByText('pinned.scopeTrigger')).not.toBeInTheDocument();
  });

  it('reads the scope pane list when a scope is given', () => {
    mocks.useAccountPanes.mockReturnValue({ isLoading: false, data: [] });
    mocks.usePanes.mockReturnValue({
      isLoading: false,
      data: [triggerPane, { ...triggerPane, id: 'pane-9', name: 'Other', scopeId: 'trigger-2' }],
    });

    render(<PinnedPanes filter={{ scopeType: 'trigger', scopeId: 'trigger-1' }} />);

    expect(mocks.usePanes).toHaveBeenCalledWith('trigger', 'trigger-1');
    expect(mocks.useAccountPanes).toHaveBeenCalledWith({ enabled: false });
    expect(screen.getByText('Hourly activity')).toBeInTheDocument();
    expect(screen.queryByText('Other')).not.toBeInTheDocument();
  });

  describe('layout', () => {
    const second: Pane = { ...triggerPane, id: 'pane-2b', name: 'Second', position: 1 };
    const third: Pane = { ...triggerPane, id: 'pane-3b', name: 'Third', position: 2 };
    const renderScoped = () => {
      mocks.useAccountPanes.mockReturnValue({ isLoading: false, data: [] });
      mocks.usePanes.mockReturnValue({ isLoading: false, data: [triggerPane, second, third] });
      render(<PinnedPanes filter={{ scopeType: 'trigger', scopeId: 'trigger-1' }} />);
    };
    const handles = () => screen.getAllByRole('button', { name: 'pinned.move' });

    it('saves the new order after a drag', () => {
      renderScoped();

      mocks.dragEnd?.({ active: { id: 'pane-3b' }, over: { id: 'pane-1' } });

      expect(mocks.reorderMutate).toHaveBeenCalledWith(
        { scopeType: 'trigger', scopeId: 'trigger-1', ids: ['pane-3b', 'pane-1', 'pane-2b'] },
        expect.any(Object),
      );
    });

    it('ignores a drop on itself or outside the list', () => {
      renderScoped();

      mocks.dragEnd?.({ active: { id: 'pane-1' }, over: { id: 'pane-1' } });
      mocks.dragEnd?.({ active: { id: 'pane-1' }, over: null });

      expect(mocks.reorderMutate).not.toHaveBeenCalled();
    });

    it('moves a pane with the arrow keys on its handle', () => {
      renderScoped();

      fireEvent.keyDown(handles()[0], { key: 'ArrowDown' });
      expect(mocks.reorderMutate).toHaveBeenLastCalledWith(
        { scopeType: 'trigger', scopeId: 'trigger-1', ids: ['pane-2b', 'pane-1', 'pane-3b'] },
        expect.any(Object),
      );

      fireEvent.keyDown(handles()[2], { key: 'ArrowUp' });
      expect(mocks.reorderMutate).toHaveBeenLastCalledWith(
        { scopeType: 'trigger', scopeId: 'trigger-1', ids: ['pane-1', 'pane-3b', 'pane-2b'] },
        expect.any(Object),
      );
    });

    it('does not move the first pane up nor the last one down', () => {
      renderScoped();

      fireEvent.keyDown(handles()[0], { key: 'ArrowUp' });
      fireEvent.keyDown(handles()[2], { key: 'ArrowDown' });

      expect(mocks.reorderMutate).not.toHaveBeenCalled();
    });

    it('has no drag handle on the account-wide list', () => {
      mocks.useAccountPanes.mockReturnValue({ isLoading: false, data: [triggerPane, groupPane] });

      render(<PinnedPanes />);

      expect(screen.queryByRole('button', { name: 'pinned.move' })).not.toBeInTheDocument();
    });

    it('toggles a pane between half and full width', () => {
      mocks.useAccountPanes.mockReturnValue({
        isLoading: false,
        data: [triggerPane, { ...second, width: 'full' }],
      });

      render(<PinnedPanes />);
      fireEvent.click(screen.getByRole('button', { name: 'pinned.widthFull' }));
      fireEvent.click(screen.getByRole('button', { name: 'pinned.widthHalf' }));

      expect(mocks.widthMutate).toHaveBeenNthCalledWith(
        1,
        { id: 'pane-1', width: 'full' },
        expect.any(Object),
      );
      expect(mocks.widthMutate).toHaveBeenNthCalledWith(
        2,
        { id: 'pane-2b', width: 'half' },
        expect.any(Object),
      );
      expect(screen.getByText('Second').closest('section')).toHaveClass('sm:col-span-2');
      expect(screen.getByText('Hourly activity').closest('section')).not.toHaveClass(
        'sm:col-span-2',
      );
    });
  });

  it('keeps the account-wide pinned list without a scope', () => {
    mocks.useAccountPanes.mockReturnValue({
      isLoading: false,
      data: [triggerPane, otherTriggerPane, groupPane],
    });

    render(<PinnedPanes />);

    expect(mocks.useAccountPanes).toHaveBeenCalledWith({ enabled: true });
    expect(screen.getByText('Other trigger activity')).toBeInTheDocument();
    expect(screen.getByText('Group activity')).toBeInTheDocument();
  });
});
