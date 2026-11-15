import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import type { Pane } from '@/domain/entities/Pane';
import { TriggerExploreTab } from '../TriggerExploreTab';

const mocks = vi.hoisted(() => ({
  usePanes: vi.fn(),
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

beforeEach(() => {
  vi.clearAllMocks();
  mocks.usePanes.mockReturnValue({ data: [pane], isLoading: false });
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

    fireEvent.click(screen.getByText('Line pane'));

    const chart = screen.getByTestId('pane-chart');
    expect(chart).toHaveAttribute('data-viz', 'line');
    expect(chart).toHaveAttribute('data-range', '7d');
    expect(chart).toHaveAttribute('data-cross', 'region');
    expect(screen.getByText('explore.panes.active')).toBeInTheDocument();
  });

  it('creates a pane with the page range instead of a hardcoded 24h', () => {
    mocks.usePanes.mockReturnValue({ data: [], isLoading: false });
    renderTab({ timeRange: '7d' });

    fireEvent.click(screen.getByText('explore.panes.save'));
    fireEvent.change(screen.getByPlaceholderText('explore.panes.namePlaceholder'), {
      target: { value: 'New pane' },
    });
    fireEvent.click(screen.getByText('common:actions.save'));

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

  it('disables saving for a custom range', () => {
    renderTab({ timeRange: 'custom' });

    expect(screen.getByText('explore.panes.save').closest('button')).toBeDisabled();
    expect(screen.getByText('explore.panes.customRange')).toBeInTheDocument();
  });

  it('updates the applied pane instead of creating a duplicate', () => {
    renderTab();

    fireEvent.click(screen.getByText('Line pane'));
    fireEvent.click(screen.getByRole('button', { name: 'explore.panes.update' }));
    // The modal footer repeats the update label.
    fireEvent.click(screen.getAllByRole('button', { name: 'explore.panes.update' })[1]);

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

    fireEvent.click(screen.getByText('Line pane'));
    fireEvent.click(screen.getByLabelText('explore.panes.unpin'));

    expect(mocks.pinMutate).toHaveBeenCalledWith(
      { id: 'pane-1', pinned: false },
      expect.anything(),
    );
  });
});
