import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import React from 'react';
import type { Pane } from '@/domain/entities/Pane';
import { TriggerExploreTab } from '../TriggerExploreTab';

const mocks = vi.hoisted(() => ({
  usePanes: vi.fn(),
  usePaneEvents: vi.fn(),
  useCreatePane: vi.fn(),
  useUpdatePane: vi.fn(),
  useDeletePane: vi.fn(),
  usePinPane: vi.fn(),
  confirm: vi.fn(),
  createMutate: vi.fn(),
  updateMutate: vi.fn(),
  deleteMutate: vi.fn(),
  pinMutate: vi.fn(),
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock('react-router-dom', () => ({
  useParams: () => ({ id: 'trigger-1' }),
}));

vi.mock('@/presentation/hooks/usePanes', () => ({
  usePanes: mocks.usePanes,
  usePaneEvents: mocks.usePaneEvents,
  useCreatePane: mocks.useCreatePane,
  useUpdatePane: mocks.useUpdatePane,
  useDeletePane: mocks.useDeletePane,
  usePinPane: mocks.usePinPane,
}));

vi.mock('@/presentation/hooks/useConfirm', () => ({
  useConfirm: () => ({ confirm: mocks.confirm }),
}));

vi.mock('@/presentation/components/features/PaneChart', () => ({
  PaneChart: ({ config }: { config: { viz: string; range: string; cross?: string } }) => (
    <div
      data-testid="pane-chart"
      data-viz={config.viz}
      data-range={config.range}
      data-cross={config.cross ?? ''}
    />
  ),
}));

vi.mock('@/presentation/components/ui', () => ({
  Badge: ({ children }: { children: React.ReactNode }) => <span>{children}</span>,
  Button: ({
    children,
    onClick,
    disabled,
    isLoading,
  }: {
    children: React.ReactNode;
    onClick?: () => void;
    disabled?: boolean;
    isLoading?: boolean;
  }) => (
    <button type="button" onClick={onClick} disabled={disabled || isLoading}>
      {children}
    </button>
  ),
  Modal: ({
    open,
    title,
    children,
    footer,
  }: {
    open: boolean;
    title: React.ReactNode;
    children: React.ReactNode;
    footer?: React.ReactNode;
  }) =>
    open ? (
      <div role="dialog">
        <h2>{title}</h2>
        {children}
        <div>{footer}</div>
      </div>
    ) : null,
  toast: { success: vi.fn(), error: vi.fn() },
}));

const pane: Pane = {
  id: 'pane-1',
  accountId: 'acc-1',
  scopeType: 'trigger',
  scopeId: 'trigger-1',
  name: 'Line pane',
  config: {
    viz: 'line',
    dimension: 'env',
    cross: 'region',
    filters: { env: 'prod' },
    range: '7d',
    interval: '1d',
  },
  pinned: true,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

const events = [
  { time: '2026-01-01T10:00:00Z', triggerId: 'trigger-1', metadata: { env: 'prod' } },
];

const renderTab = ({
  events: tabEvents = events,
  timeRange = '24h',
}: { events?: typeof events; timeRange?: '24h' | '7d' | 'custom' } = {}) =>
  render(
    <TriggerExploreTab
      events={tabEvents}
      metadataSchema={{ triggerId: 'trigger-1', fields: { env: 'string' }, totalEventsAnalyzed: 1 }}
      color="var(--color-primary)"
      isLoading={false}
      timeRange={timeRange}
    />,
  );

const liveChart = () => screen.getAllByTestId('pane-chart')[0];

beforeEach(() => {
  vi.clearAllMocks();
  mocks.usePanes.mockReturnValue({ data: [pane], isLoading: false });
  mocks.usePaneEvents.mockReturnValue({ events: [], isLoading: false });
  mocks.useCreatePane.mockReturnValue({ mutate: mocks.createMutate, isPending: false });
  mocks.useUpdatePane.mockReturnValue({ mutate: mocks.updateMutate, isPending: false });
  mocks.useDeletePane.mockReturnValue({ mutate: mocks.deleteMutate, isPending: false });
  mocks.usePinPane.mockReturnValue({ mutate: mocks.pinMutate, isPending: false });
  mocks.confirm.mockResolvedValue(true);
});

describe('TriggerExploreTab panes', () => {
  it('keeps the saved panes visible when the trigger has no events', () => {
    renderTab({ events: [] });

    expect(screen.getByText('Line pane')).toBeInTheDocument();
    expect(screen.getByText('explore.emptyTitle')).toBeInTheDocument();
  });

  it('applies the full pane config, including unsupported viz and cross', () => {
    renderTab();

    fireEvent.click(screen.getByLabelText('explore.panes.edit'));

    const chart = liveChart();
    expect(chart).toHaveAttribute('data-viz', 'line');
    expect(chart).toHaveAttribute('data-range', '7d');
    expect(chart).toHaveAttribute('data-cross', 'region');
    expect(screen.getByLabelText('explore.name')).toHaveValue('Line pane');
  });

  it('creates a pane with the page range and the builder name', () => {
    mocks.usePanes.mockReturnValue({ data: [], isLoading: false });
    renderTab({ timeRange: '7d' });

    fireEvent.change(screen.getByLabelText('explore.name'), {
      target: { value: 'New pane' },
    });
    fireEvent.click(screen.getByText('explore.panes.save'));

    expect(mocks.createMutate).toHaveBeenCalledWith(
      expect.objectContaining({
        scopeType: 'trigger',
        scopeId: 'trigger-1',
        name: 'New pane',
        config: expect.objectContaining({ range: '7d', interval: '1d' }),
      }),
      expect.anything(),
    );
  });

  it('saves panes in the scope it is given instead of the route', () => {
    mocks.usePanes.mockReturnValue({ data: [], isLoading: false });
    render(
      <TriggerExploreTab
        events={events}
        color="var(--color-primary)"
        isLoading={false}
        timeRange="24h"
        scope={{ type: 'group', id: 'group-1' }}
      />,
    );

    fireEvent.click(screen.getByText('explore.panes.save'));

    expect(mocks.usePanes).toHaveBeenCalledWith('group', 'group-1');
    expect(mocks.createMutate).toHaveBeenCalledWith(
      expect.objectContaining({ scopeType: 'group', scopeId: 'group-1' }),
      expect.anything(),
    );
  });

  it('disables saving for a custom range', () => {
    renderTab({ timeRange: 'custom' });

    expect(screen.getByText('explore.panes.save').closest('button')).toBeDisabled();
    expect(screen.getByText('explore.panes.customRange')).toBeInTheDocument();
  });

  it('updates the applied pane instead of creating a duplicate', () => {
    renderTab();

    fireEvent.click(screen.getByLabelText('explore.panes.edit'));
    fireEvent.click(screen.getByRole('button', { name: 'explore.panes.update' }));

    expect(mocks.updateMutate).toHaveBeenCalledWith(
      { id: 'pane-1', data: { name: 'Line pane', config: pane.config } },
      expect.anything(),
    );
    expect(mocks.createMutate).not.toHaveBeenCalled();
  });

  it('deletes a pane after confirmation', async () => {
    renderTab();

    fireEvent.click(screen.getByLabelText('explore.panes.delete'));

    await waitFor(() =>
      expect(mocks.deleteMutate).toHaveBeenCalledWith('pane-1', expect.anything()),
    );
    expect(mocks.confirm).toHaveBeenCalled();
  });

  it('pins the active pane through the pin mutation', () => {
    renderTab();

    fireEvent.click(screen.getByLabelText('explore.panes.edit'));
    fireEvent.click(screen.getByLabelText('explore.panes.unpin'));

    expect(mocks.pinMutate).toHaveBeenCalledWith(
      { id: 'pane-1', pinned: false },
      expect.anything(),
    );
  });

  it('pins a new pane with the builder config', () => {
    mocks.usePanes.mockReturnValue({ data: [], isLoading: false });
    renderTab();

    fireEvent.click(screen.getByText('explore.panes.pin'));

    expect(mocks.createMutate).toHaveBeenCalledWith(
      expect.objectContaining({ name: 'explore.autoTitle.by', pinned: true }),
      expect.anything(),
    );
  });

  it('crosses two dimensions and unlocks the heatmap', () => {
    renderTab();

    const crossRow = screen.getByText('explore.crossWith').parentElement as HTMLElement;
    fireEvent.click(
      within(crossRow).getByRole('button', { name: 'explore.dimensions.weekday' }),
    );

    expect(liveChart()).toHaveAttribute('data-cross', 'weekday');
    expect(liveChart()).toHaveAttribute('data-viz', 'heatmap');
    expect(
      within(screen.getByText('explore.as').parentElement as HTMLElement).getByRole('button', {
        name: 'explore.visualizations.stack',
      }),
    ).toBeInTheDocument();
  });

  it('drops a cross-only viz when the cross is cleared through the dimension', () => {
    renderTab();

    const crossRow = screen.getByText('explore.crossWith').parentElement as HTMLElement;
    fireEvent.click(
      within(crossRow).getByRole('button', { name: 'explore.dimensions.weekday' }),
    );
    expect(liveChart()).toHaveAttribute('data-viz', 'heatmap');

    const showRow = screen.getByText('explore.show').parentElement as HTMLElement;
    fireEvent.click(
      within(showRow).getByRole('button', { name: 'explore.dimensions.weekday' }),
    );

    expect(liveChart()).toHaveAttribute('data-cross', '');
    expect(liveChart()).toHaveAttribute('data-viz', 'bars');
  });

  it('keeps the applied viz when the dimension changes before saving', () => {
    mocks.usePanes.mockReturnValue({ data: [pane], isLoading: false });
    renderTab();

    fireEvent.click(screen.getByLabelText('explore.panes.edit'));
    const showRow = screen.getByText('explore.show').parentElement as HTMLElement;
    fireEvent.click(
      within(showRow).getByRole('button', { name: 'explore.dimensions.weekday' }),
    );
    fireEvent.click(screen.getByText('explore.panes.save'));

    expect(mocks.createMutate).toHaveBeenCalledWith(
      expect.objectContaining({
        // Detaching from the applied pane clears its name, so the auto title
        // wins instead of duplicating "Line pane".
        name: 'explore.autoTitle.by',
        config: expect.objectContaining({ viz: 'line', dimension: 'weekday' }),
      }),
      expect.anything(),
    );
  });

  it('shows a dashed empty state that focuses the builder', () => {
    mocks.usePanes.mockReturnValue({ data: [], isLoading: false });
    renderTab();

    const empty = screen.getByText('explore.panes.empty');
    fireEvent.click(empty);

    expect(screen.getByLabelText('explore.name')).toHaveFocus();
  });
});
