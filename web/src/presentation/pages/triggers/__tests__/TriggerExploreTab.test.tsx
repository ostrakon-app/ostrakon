import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import React from 'react';
import type { Pane } from '@/domain/entities/Pane';
import { TriggerExploreTab } from '../TriggerExploreTab';

const mocks = vi.hoisted(() => ({
  usePanes: vi.fn(),
  useCreatePane: vi.fn(),
  useUpdatePane: vi.fn(),
  useDeletePane: vi.fn(),
  confirm: vi.fn(),
  createMutate: vi.fn(),
  updateMutate: vi.fn(),
  deleteMutate: vi.fn(),
  searchParams: new URLSearchParams(),
  setSearchParams: vi.fn(),
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock('react-router-dom', () => ({
  useParams: () => ({ id: 'trigger-1' }),
  useSearchParams: () => [mocks.searchParams, mocks.setSearchParams],
}));

vi.mock('@/presentation/hooks/usePanes', () => ({
  usePanes: mocks.usePanes,
  useCreatePane: mocks.useCreatePane,
  useUpdatePane: mocks.useUpdatePane,
  useDeletePane: mocks.useDeletePane,
}));

vi.mock('@/presentation/hooks/useConfirm', () => ({
  useConfirm: () => ({ confirm: mocks.confirm }),
}));

vi.mock('@/presentation/components/features/PaneChart', () => ({
  PaneChart: ({
    config,
  }: {
    config: { viz: string; range: string; cross?: string; measure?: string };
  }) => (
    <div
      data-testid="pane-chart"
      data-measure={config.measure}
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
  position: 0,
  width: 'half',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

const events = [
  { time: '2026-01-01T10:00:00Z', triggerId: 'trigger-1', metadata: { env: 'prod' } },
];

const renderTab = ({
  events: tabEvents = events,
  timeRange = '24h',
  fields = { env: 'string' },
}: {
  events?: typeof events;
  timeRange?: '24h' | '7d' | 'custom';
  fields?: Record<string, 'string' | 'number'>;
} = {}) =>
  render(
    <TriggerExploreTab
      events={tabEvents}
      metadataSchema={{ triggerId: 'trigger-1', fields, totalEventsAnalyzed: 1 }}
      color="var(--color-primary)"
      isLoading={false}
      timeRange={timeRange}
    />,
  );

const liveChart = () => screen.getAllByTestId('pane-chart')[0];

beforeEach(() => {
  vi.clearAllMocks();
  mocks.searchParams = new URLSearchParams();
  mocks.usePanes.mockReturnValue({ data: [pane], isLoading: false });
  mocks.useCreatePane.mockReturnValue({ mutate: mocks.createMutate, isPending: false });
  mocks.useUpdatePane.mockReturnValue({ mutate: mocks.updateMutate, isPending: false });
  mocks.useDeletePane.mockReturnValue({ mutate: mocks.deleteMutate, isPending: false });
  mocks.confirm.mockResolvedValue(true);
});

const mapPane: Pane = {
  ...pane,
  id: 'pane-map',
  name: 'Map pane',
  config: { viz: 'map', dimension: '@country', interval: '1d' },
};

const asRow = () => screen.getByText('explore.as').parentElement as HTMLElement;
const showRow = () => screen.getByText('explore.show').parentElement as HTMLElement;
const crossRow = () => screen.getByText('explore.crossWith').parentElement as HTMLElement;
const chipNames = (row: HTMLElement) =>
  within(row)
    .getAllByRole('button')
    .map((button) => button.textContent);

describe('TriggerExploreTab map visualization', () => {
  beforeEach(() => {
    mocks.usePanes.mockReturnValue({ data: [], isLoading: false });
  });

  it('offers the map first, only for the country dimension', () => {
    renderTab();
    expect(chipNames(asRow())).not.toContain('explore.visualizations.map');

    fireEvent.click(within(showRow()).getByRole('button', { name: 'explore.dimensions.country' }));

    expect(chipNames(asRow())).toEqual([
      'explore.visualizations.map',
      'explore.visualizations.bars',
      'explore.visualizations.line',
      'explore.visualizations.donut',
      'explore.visualizations.table',
    ]);
  });

  it('selects the map by default when choosing the country dimension', () => {
    renderTab();

    fireEvent.click(within(showRow()).getByRole('button', { name: 'explore.dimensions.country' }));

    expect(liveChart()).toHaveAttribute('data-viz', 'map');
    expect(
      within(asRow()).getByRole('button', { name: 'explore.visualizations.map' }),
    ).toHaveAttribute('aria-pressed', 'true');
  });

  it('shows the map even when the trigger has no events', () => {
    renderTab({ events: [] });

    fireEvent.click(within(showRow()).getByRole('button', { name: 'explore.dimensions.country' }));

    expect(screen.queryByText('explore.emptyTitle')).not.toBeInTheDocument();
    expect(liveChart()).toHaveAttribute('data-viz', 'map');
  });

  it('never offers @country as a breakdown', () => {
    renderTab();

    expect(
      within(crossRow()).queryByRole('button', { name: 'explore.dimensions.country' }),
    ).toBeNull();
    expect(
      within(crossRow()).getByRole('button', { name: 'explore.dimensions.weekday' }),
    ).toBeInTheDocument();
  });

  it('drops the map when a breakdown is added or the dimension changes', () => {
    renderTab();
    fireEvent.click(within(showRow()).getByRole('button', { name: 'explore.dimensions.country' }));

    fireEvent.click(within(crossRow()).getByRole('button', { name: 'explore.dimensions.weekday' }));
    expect(liveChart()).toHaveAttribute('data-viz', 'heatmap');
    expect(chipNames(asRow())).not.toContain('explore.visualizations.map');

    fireEvent.click(within(crossRow()).getByRole('button', { name: 'explore.crossNone' }));
    expect(liveChart()).toHaveAttribute('data-viz', 'map');

    fireEvent.click(within(showRow()).getByRole('button', { name: 'explore.dimensions.weekday' }));
    expect(liveChart()).toHaveAttribute('data-viz', 'bars');
  });

  it('serialises a map pane with the country dimension when pinning', () => {
    renderTab({ timeRange: '7d' });
    fireEvent.click(within(showRow()).getByRole('button', { name: 'explore.dimensions.country' }));

    fireEvent.click(screen.getByText('explore.panes.pin'));

    expect(mocks.createMutate).toHaveBeenCalledWith(
      expect.objectContaining({
        config: { viz: 'map', dimension: '@country', interval: '1d' },
      }),
      expect.anything(),
    );
  });

  it('pins a new map pane in one step', () => {
    renderTab();
    fireEvent.click(within(showRow()).getByRole('button', { name: 'explore.dimensions.country' }));

    fireEvent.click(screen.getByText('explore.panes.pin'));

    expect(mocks.createMutate).toHaveBeenCalledWith(
      expect.objectContaining({
        config: expect.objectContaining({ viz: 'map', dimension: '@country' }),
      }),
      expect.anything(),
    );
  });

  it('deserialises a saved map pane back into the builder with the map selected', () => {
    mocks.usePanes.mockReturnValue({ data: [mapPane], isLoading: false });
    mocks.searchParams = new URLSearchParams('tab=explore&pane=pane-map');
    renderTab();

    expect(liveChart()).toHaveAttribute('data-viz', 'map');
    expect(
      within(showRow()).getByRole('button', { name: 'explore.dimensions.country' }),
    ).toHaveAttribute('aria-pressed', 'true');
    expect(
      within(asRow()).getByRole('button', { name: 'explore.visualizations.map' }),
    ).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getAllByText('explore.map.subtitle').length).toBeGreaterThan(0);
  });

  it('opens the pane named in the query string, as linked from the Overview', () => {
    mocks.usePanes.mockReturnValue({ data: [mapPane], isLoading: false });
    mocks.searchParams = new URLSearchParams('tab=explore&pane=pane-map');
    renderTab();

    expect(liveChart()).toHaveAttribute('data-viz', 'map');
    expect(screen.getByLabelText('explore.name')).toHaveValue('Map pane');
    // The pane stays in the URL so a reload keeps the edit mode.
    expect(mocks.setSearchParams).not.toHaveBeenCalled();
  });
});

describe('TriggerExploreTab panes', () => {
  it('does not list the other panes in Explore', () => {
    renderTab();

    expect(screen.queryByText('Line pane')).not.toBeInTheDocument();
    expect(screen.getAllByTestId('pane-chart')).toHaveLength(1);
  });

  it('shows the empty state when the trigger has no events', () => {
    renderTab({ events: [] });

    expect(screen.getByText('explore.emptyTitle')).toBeInTheDocument();
  });

  it('applies the full pane config, including unsupported viz and cross', () => {
    mocks.searchParams = new URLSearchParams('tab=explore&pane=pane-1');
    renderTab();

    const chart = liveChart();
    expect(chart).toHaveAttribute('data-viz', 'line');
    expect(chart).toHaveAttribute('data-range', '7d');
    expect(chart).toHaveAttribute('data-cross', 'region');
    expect(screen.getByLabelText('explore.name')).toHaveValue('Line pane');
  });

  it('pins a pane that follows the page, with the builder name', () => {
    mocks.usePanes.mockReturnValue({ data: [], isLoading: false });
    renderTab({ timeRange: '7d' });

    fireEvent.change(screen.getByLabelText('explore.name'), {
      target: { value: 'New pane' },
    });
    fireEvent.click(screen.getByText('explore.panes.pin'));

    expect(mocks.createMutate).toHaveBeenCalledWith(
      expect.objectContaining({
        scopeType: 'trigger',
        scopeId: 'trigger-1',
        name: 'New pane',
        config: { viz: 'bars', dimension: 'hour', interval: '1d' },
      }),
      expect.anything(),
    );
  });

  it('saves an explicit range as an override and can go back to following the page', () => {
    mocks.usePanes.mockReturnValue({ data: [], isLoading: false });
    renderTab();

    fireEvent.click(screen.getByRole('button', { name: '7d' }));
    expect(screen.getByTestId('pane-chart')).toHaveAttribute('data-range', '7d');
    fireEvent.click(screen.getByRole('button', { name: 'explore.rangeFollow' }));
    expect(screen.getByTestId('pane-chart')).not.toHaveAttribute('data-range');
    fireEvent.click(screen.getByRole('button', { name: '30d' }));
    fireEvent.click(screen.getByText('explore.panes.pin'));

    expect(mocks.createMutate).toHaveBeenCalledWith(
      expect.objectContaining({ config: expect.objectContaining({ range: '30d' }) }),
      expect.anything(),
    );
  });

  it('edits the range of a saved pane in place, back to the page included', () => {
    mocks.searchParams = new URLSearchParams('tab=explore&pane=pane-1');
    renderTab();
    fireEvent.click(screen.getByRole('button', { name: 'explore.rangeFollow' }));
    fireEvent.click(screen.getByRole('button', { name: 'explore.panes.update' }));

    const [{ data }] = mocks.updateMutate.mock.calls[0];
    expect(mocks.updateMutate).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'pane-1' }),
      expect.anything(),
    );
    expect(data.config.range).toBeUndefined();
  });

  it('pins panes in the scope it is given instead of the route', () => {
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

    fireEvent.click(screen.getByText('explore.panes.pin'));

    expect(mocks.usePanes).toHaveBeenCalledWith('group', 'group-1');
    expect(mocks.createMutate).toHaveBeenCalledWith(
      expect.objectContaining({ scopeType: 'group', scopeId: 'group-1' }),
      expect.anything(),
    );
  });

  it('still pins for a custom page range: the pane follows it', () => {
    renderTab({ timeRange: 'custom' });

    expect(screen.getByText('explore.panes.pin').closest('button')).not.toBeDisabled();
  });

  it('updates the applied pane instead of creating a duplicate', () => {
    mocks.searchParams = new URLSearchParams('tab=explore&pane=pane-1');
    renderTab();
    fireEvent.click(screen.getByRole('button', { name: 'explore.panes.update' }));

    expect(mocks.updateMutate).toHaveBeenCalledWith(
      { id: 'pane-1', data: { name: 'Line pane', config: pane.config } },
      expect.anything(),
    );
    expect(mocks.createMutate).not.toHaveBeenCalled();
  });

  it('pins a new pane with the builder config', () => {
    mocks.usePanes.mockReturnValue({ data: [], isLoading: false });
    renderTab();

    fireEvent.click(screen.getByText('explore.panes.pin'));

    expect(mocks.createMutate).toHaveBeenCalledWith(
      expect.objectContaining({ name: 'explore.autoTitle.by' }),
      expect.anything(),
    );
    expect(mocks.createMutate.mock.calls[0][0]).not.toHaveProperty('pinned');
  });

  it('offers a single Pin button in a free exploration, never a Save or a Delete', () => {
    renderTab();

    expect(screen.getByText('explore.panes.pin')).toBeInTheDocument();
    expect(screen.queryByText('explore.panes.save')).not.toBeInTheDocument();
    expect(screen.queryByText('explore.panes.update')).not.toBeInTheDocument();
    expect(screen.queryByText('explore.panes.delete')).not.toBeInTheDocument();
  });

  it('goes back to the Overview once the pane is pinned', () => {
    mocks.searchParams = new URLSearchParams('tab=explore');
    renderTab();
    mocks.createMutate.mockImplementation((_data, options) => options.onSuccess());

    fireEvent.click(screen.getByText('explore.panes.pin'));

    const next = mocks.setSearchParams.mock.calls[0][0] as URLSearchParams;
    expect(next.has('tab')).toBe(false);
  });

  it('crosses two dimensions and unlocks the heatmap', () => {
    renderTab();

    const crossRow = screen.getByText('explore.crossWith').parentElement as HTMLElement;
    fireEvent.click(within(crossRow).getByRole('button', { name: 'explore.dimensions.weekday' }));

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
    fireEvent.click(within(crossRow).getByRole('button', { name: 'explore.dimensions.weekday' }));
    expect(liveChart()).toHaveAttribute('data-viz', 'heatmap');

    const showRow = screen.getByText('explore.show').parentElement as HTMLElement;
    fireEvent.click(within(showRow).getByRole('button', { name: 'explore.dimensions.weekday' }));

    expect(liveChart()).toHaveAttribute('data-cross', '');
    expect(liveChart()).toHaveAttribute('data-viz', 'bars');
  });

  it('keeps the applied viz and the update target when the dimension changes in edit mode', () => {
    mocks.usePanes.mockReturnValue({ data: [pane], isLoading: false });
    mocks.searchParams = new URLSearchParams('tab=explore&pane=pane-1');
    renderTab();
    const showRow = screen.getByText('explore.show').parentElement as HTMLElement;
    fireEvent.click(within(showRow).getByRole('button', { name: 'explore.dimensions.weekday' }));
    fireEvent.click(screen.getByText('explore.panes.update'));

    expect(mocks.updateMutate).toHaveBeenCalledWith(
      expect.objectContaining({
        id: 'pane-1',
        data: expect.objectContaining({
          name: 'Line pane',
          config: expect.objectContaining({ viz: 'line', dimension: 'weekday' }),
        }),
      }),
      expect.anything(),
    );
    expect(mocks.createMutate).not.toHaveBeenCalled();
  });
});

describe('TriggerExploreTab edit mode', () => {
  beforeEach(() => {
    mocks.searchParams = new URLSearchParams('tab=explore&pane=pane-1');
  });

  it('opens the pane in edit mode with its full config and an indicator', () => {
    renderTab();

    expect(screen.getByText('explore.editing')).toBeInTheDocument();
    const chart = liveChart();
    expect(chart).toHaveAttribute('data-viz', 'line');
    expect(chart).toHaveAttribute('data-range', '7d');
    expect(chart).toHaveAttribute('data-cross', 'region');
    expect(screen.getByLabelText('explore.name')).toHaveValue('Line pane');
    expect(screen.getAllByTestId('pane-chart')).toHaveLength(1);
  });

  it('shows no edit indicator in a free exploration', () => {
    mocks.searchParams = new URLSearchParams('tab=explore');
    renderTab();

    expect(screen.queryByText('explore.editing')).not.toBeInTheDocument();
    expect(screen.queryByText('common:actions.cancel')).not.toBeInTheDocument();
  });

  it('saves through the update call, never a create', () => {
    renderTab();

    fireEvent.click(screen.getByRole('button', { name: 'explore.panes.update' }));

    expect(mocks.updateMutate).toHaveBeenCalledWith(
      { id: 'pane-1', data: { name: 'Line pane', config: pane.config } },
      expect.anything(),
    );
    expect(mocks.createMutate).not.toHaveBeenCalled();
  });

  it('keeps updating the same pane after the builder is changed, filters included', () => {
    renderTab();

    fireEvent.click(within(crossRow()).getByRole('button', { name: 'explore.crossNone' }));
    fireEvent.click(screen.getByRole('button', { name: 'explore.panes.update' }));

    expect(mocks.updateMutate).toHaveBeenCalledWith(
      expect.objectContaining({
        id: 'pane-1',
        data: expect.objectContaining({
          config: expect.objectContaining({ range: '7d', filters: { env: 'prod' } }),
        }),
      }),
      expect.anything(),
    );
    expect(mocks.createMutate).not.toHaveBeenCalled();
  });

  it('goes back to the Overview after a successful save', () => {
    mocks.updateMutate.mockImplementation((_data, options) => options.onSuccess());
    renderTab();

    fireEvent.click(screen.getByRole('button', { name: 'explore.panes.update' }));

    const next = mocks.setSearchParams.mock.calls[0][0] as URLSearchParams;
    expect(next.has('pane')).toBe(false);
    expect(next.has('tab')).toBe(false);
  });

  it('offers Save and Delete in edit mode, and no Pin', () => {
    renderTab();

    expect(screen.getByText('explore.panes.update')).toBeInTheDocument();
    expect(screen.getByText('explore.panes.delete')).toBeInTheDocument();
    expect(screen.queryByText('explore.panes.pin')).not.toBeInTheDocument();
  });

  it('deletes the pane after confirmation, then goes back to the Overview', async () => {
    mocks.deleteMutate.mockImplementation((_id, options) => options.onSuccess());
    renderTab();

    fireEvent.click(screen.getByText('explore.panes.delete'));

    await waitFor(() => expect(mocks.deleteMutate).toHaveBeenCalledWith('pane-1', expect.anything()));
    expect(mocks.confirm).toHaveBeenCalledTimes(1);
    const next = mocks.setSearchParams.mock.calls[0][0] as URLSearchParams;
    expect(next.has('pane')).toBe(false);
    expect(next.has('tab')).toBe(false);
  });

  it('does nothing when the delete confirmation is cancelled', async () => {
    mocks.confirm.mockResolvedValue(false);
    renderTab();

    fireEvent.click(screen.getByText('explore.panes.delete'));

    await waitFor(() => expect(mocks.confirm).toHaveBeenCalledTimes(1));
    expect(mocks.deleteMutate).not.toHaveBeenCalled();
    expect(mocks.setSearchParams).not.toHaveBeenCalled();
  });

  it('cancels back to the Overview without calling the API', () => {
    renderTab();

    fireEvent.click(screen.getByText('common:actions.cancel'));

    const next = mocks.setSearchParams.mock.calls[0][0] as URLSearchParams;
    expect(next.has('pane')).toBe(false);
    expect(next.has('tab')).toBe(false);
    expect(mocks.updateMutate).not.toHaveBeenCalled();
    expect(mocks.createMutate).not.toHaveBeenCalled();
  });

  it('falls back to a free exploration with a message for an unknown pane', () => {
    mocks.searchParams = new URLSearchParams('tab=explore&pane=gone');
    renderTab();

    expect(screen.getByRole('status')).toHaveTextContent('explore.paneUnavailable');
    expect(screen.queryByText('explore.editing')).not.toBeInTheDocument();
    expect(screen.getByLabelText('explore.name')).toHaveValue('');
    const next = mocks.setSearchParams.mock.calls[0][0] as URLSearchParams;
    expect(next.has('pane')).toBe(false);
    expect(next.get('tab')).toBe('explore');
  });
});

const measureRow = () => screen.getByText('explore.measure').parentElement as HTMLElement;

describe('TriggerExploreTab measure (BEC-312)', () => {
  beforeEach(() => {
    mocks.usePanes.mockReturnValue({ data: [], isLoading: false });
  });

  it('offers no measure row when no metadata key is numeric', () => {
    renderTab();
    expect(screen.queryByText('explore.measure')).toBeNull();
  });

  it('offers a count and one sum per numeric key', () => {
    renderTab({ fields: { env: 'string', cost_usd: 'number', tokens: 'number' } });

    expect(chipNames(measureRow())).toEqual([
      'explore.measureCount',
      'explore.measureSum',
      'explore.measureSum',
    ]);
    expect(
      within(measureRow()).getByRole('button', { name: 'explore.measureCount' }),
    ).toHaveAttribute('aria-pressed', 'true');
  });

  it('pins a pane that sums the chosen key, and a count pane without measure', () => {
    renderTab({ fields: { env: 'string', cost_usd: 'number' } });

    fireEvent.click(within(measureRow()).getAllByRole('button')[1]);
    expect(liveChart()).toHaveAttribute('data-measure', 'sum:cost_usd');
    fireEvent.click(screen.getByText('explore.panes.pin'));
    expect(mocks.createMutate).toHaveBeenLastCalledWith(
      expect.objectContaining({ config: expect.objectContaining({ measure: 'sum:cost_usd' }) }),
      expect.anything(),
    );

    fireEvent.click(within(measureRow()).getByRole('button', { name: 'explore.measureCount' }));
    fireEvent.click(screen.getByText('explore.panes.pin'));
    expect(mocks.createMutate.mock.calls[1][0].config).not.toHaveProperty('measure');
  });

  it('loads the measure of an existing pane and keeps its key when the schema lost it', () => {
    const summedPane: Pane = {
      ...pane,
      id: 'pane-sum',
      config: { viz: 'bars', dimension: 'env', interval: '1d', measure: 'sum:cost_usd' },
    };
    mocks.usePanes.mockReturnValue({ data: [summedPane], isLoading: false });
    mocks.searchParams = new URLSearchParams('pane=pane-sum');

    renderTab();

    expect(chipNames(measureRow())).toEqual(['explore.measureCount', 'explore.measureSum']);
    expect(liveChart()).toHaveAttribute('data-measure', 'sum:cost_usd');
  });

  it('never selects the map when the country dimension is chosen after a sum', () => {
    renderTab({ fields: { env: 'string', cost_usd: 'number' } });
    fireEvent.click(within(measureRow()).getAllByRole('button')[1]);

    fireEvent.click(within(showRow()).getByRole('button', { name: 'explore.dimensions.country' }));

    expect(liveChart()).not.toHaveAttribute('data-viz', 'map');
    expect(liveChart()).toHaveAttribute('data-measure', 'sum:cost_usd');
    expect(chipNames(asRow())).not.toContain('explore.visualizations.map');
  });

  it('drops the map when a sum is chosen on the country dimension', () => {
    renderTab({ fields: { env: 'string', cost_usd: 'number' } });
    fireEvent.click(within(showRow()).getByRole('button', { name: 'explore.dimensions.country' }));
    expect(liveChart()).toHaveAttribute('data-viz', 'map');

    fireEvent.click(within(measureRow()).getAllByRole('button')[1]);

    expect(liveChart()).toHaveAttribute('data-viz', 'bars');
    expect(chipNames(asRow())).not.toContain('explore.visualizations.map');
  });
});
