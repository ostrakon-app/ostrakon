import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import React from 'react';
import type { Pane } from '@/domain/entities/Pane';
import { toast } from '@/presentation/components/ui';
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
  public: false,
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
  stats,
  canMakePublic,
}: {
  canMakePublic?: boolean;
  events?: typeof events;
  timeRange?: '24h' | '7d' | 'custom';
  fields?: Record<string, 'string' | 'number'>;
  stats?: Record<string, { present?: number; distinct?: number; distinctCapped?: boolean }>;
} = {}) =>
  render(
    <TriggerExploreTab
      events={tabEvents}
      metadataSchema={{ triggerId: 'trigger-1', fields, stats, totalEventsAnalyzed: 1000 }}
      color="var(--color-primary)"
      isLoading={false}
      timeRange={timeRange}
      canMakePublic={canMakePublic}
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

const asRow = () => screen.getByText('explore.sentence.as').parentElement as HTMLElement;
const showRow = () => screen.getByText('explore.sentence.by').parentElement as HTMLElement;
const crossRow = () => screen.getByText('explore.sentence.thenBy').parentElement as HTMLElement;
const pickKey = (row: HTMLElement, name: string) => {
  fireEvent.click(within(row).getByRole('button'));
  fireEvent.click(screen.getByRole('option', { name }));
};
const pickShow = (name: string) => pickKey(showRow(), name);
const pickCross = (name: string) => {
  const add = screen.queryByRole('button', { name: 'explore.sentence.addBreakdown' });
  if (add) fireEvent.click(add);
  pickKey(crossRow(), name);
};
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

    pickShow('explore.dimensions.country');

    expect(chipNames(asRow())).toEqual([
      'explore.visualizations.map',
      'explore.visualizations.bars',
      'explore.visualizations.donut',
      'explore.visualizations.table',
    ]);
  });

  it('selects the map by default when choosing the country dimension', () => {
    renderTab();

    pickShow('explore.dimensions.country');

    expect(liveChart()).toHaveAttribute('data-viz', 'map');
    expect(
      within(asRow()).getByRole('button', { name: 'explore.visualizations.map' }),
    ).toHaveAttribute('aria-pressed', 'true');
  });

  it('shows the map even when the trigger has no events', () => {
    renderTab({ events: [] });

    pickShow('explore.dimensions.country');

    expect(screen.queryByText('explore.emptyTitle')).not.toBeInTheDocument();
    expect(liveChart()).toHaveAttribute('data-viz', 'map');
  });

  it('lists @country in the breakdown picker, disabled with its reason', () => {
    renderTab();

    fireEvent.click(screen.getByRole('button', { name: 'explore.sentence.addBreakdown' }));
    fireEvent.click(within(crossRow()).getByRole('button'));
    const country = screen.getByRole('option', { name: 'explore.dimensions.country' });
    expect(country).toHaveAttribute('aria-disabled', 'true');
    expect(country).toHaveTextContent('explore.keys.noBreakdown');
    fireEvent.click(country);

    expect(liveChart()).toHaveAttribute('data-cross', '');
    expect(screen.getByRole('option', { name: 'explore.dimensions.weekday' })).not.toHaveAttribute(
      'aria-disabled',
    );
  });

  it('drops the map when a breakdown is added or the dimension changes', () => {
    renderTab();
    pickShow('explore.dimensions.country');

    pickCross('explore.dimensions.weekday');
    expect(liveChart()).toHaveAttribute('data-viz', 'heatmap');
    expect(chipNames(asRow())).not.toContain('explore.visualizations.map');

    pickCross('explore.crossNone');
    expect(liveChart()).toHaveAttribute('data-viz', 'map');

    pickShow('explore.dimensions.weekday');
    expect(liveChart()).toHaveAttribute('data-viz', 'bars');
  });

  it('serialises a map pane with the country dimension when pinning', () => {
    renderTab({ timeRange: '7d' });
    pickShow('explore.dimensions.country');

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
    pickShow('explore.dimensions.country');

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
    expect(within(showRow()).getByRole('button')).toHaveTextContent('explore.dimensions.country');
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

    pickCross('explore.dimensions.weekday');

    expect(liveChart()).toHaveAttribute('data-cross', 'weekday');
    expect(liveChart()).toHaveAttribute('data-viz', 'heatmap');
    expect(
      within(screen.getByText('explore.sentence.as').parentElement as HTMLElement).getByRole('button', {
        name: 'explore.visualizations.stack',
      }),
    ).toBeInTheDocument();
  });

  it('drops a cross-only viz when the cross is cleared, and locks the crossed key in Show', () => {
    renderTab();

    pickCross('explore.dimensions.weekday');
    expect(liveChart()).toHaveAttribute('data-viz', 'heatmap');

    fireEvent.click(within(showRow()).getByRole('button'));
    expect(screen.getByRole('option', { name: 'explore.dimensions.weekday' })).toHaveAttribute(
      'aria-disabled',
      'true',
    );
    fireEvent.keyDown(screen.getByRole('combobox'), { key: 'Escape' });
    pickCross('explore.crossNone');

    expect(liveChart()).toHaveAttribute('data-cross', '');
    expect(liveChart()).toHaveAttribute('data-viz', 'bars');
  });

  it('keeps the update target and filters, and leaves the legacy Line, when the key changes', () => {
    mocks.usePanes.mockReturnValue({ data: [pane], isLoading: false });
    mocks.searchParams = new URLSearchParams('tab=explore&pane=pane-1');
    renderTab();
    pickShow('explore.dimensions.weekday');
    fireEvent.click(screen.getByText('explore.panes.update'));

    expect(mocks.updateMutate).toHaveBeenCalledWith(
      expect.objectContaining({
        id: 'pane-1',
        data: expect.objectContaining({
          name: 'Line pane',
          config: expect.objectContaining({
            viz: 'heatmap',
            dimension: 'weekday',
            filters: { env: 'prod' },
          }),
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

    pickCross('explore.crossNone');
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

    fireEvent.click(screen.getByText('explore.backToOverview'));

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
    expect(screen.getByLabelText('explore.name')).toHaveValue('explore.autoTitle.by');
    const next = mocks.setSearchParams.mock.calls[0][0] as URLSearchParams;
    expect(next.has('pane')).toBe(false);
    expect(next.get('tab')).toBe('explore');
  });
});

const measureRow = () => screen.getByText('explore.sentence.count').parentElement as HTMLElement;

describe('TriggerExploreTab measure (BEC-312)', () => {
  beforeEach(() => {
    mocks.usePanes.mockReturnValue({ data: [], isLoading: false });
  });

  it('offers only the count when no metadata key is numeric', () => {
    renderTab();
    expect(chipNames(measureRow())).toEqual(['explore.measureCount']);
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

    pickShow('explore.dimensions.country');

    expect(liveChart()).not.toHaveAttribute('data-viz', 'map');
    expect(liveChart()).toHaveAttribute('data-measure', 'sum:cost_usd');
    expect(chipNames(asRow())).not.toContain('explore.visualizations.map');
  });

  it('drops the map when a sum is chosen on the country dimension', () => {
    renderTab({ fields: { env: 'string', cost_usd: 'number' } });
    pickShow('explore.dimensions.country');
    expect(liveChart()).toHaveAttribute('data-viz', 'map');

    fireEvent.click(within(measureRow()).getAllByRole('button')[1]);

    expect(liveChart()).toHaveAttribute('data-viz', 'bars');
    expect(chipNames(asRow())).not.toContain('explore.visualizations.map');
  });
});

const vizNames = () => chipNames(asRow());
const nameInput = () => screen.getByLabelText('explore.name') as HTMLInputElement;

describe('TriggerExploreTab sentence and valid views (BEC-361)', () => {
  beforeEach(() => {
    mocks.usePanes.mockReturnValue({ data: [], isLoading: false });
  });

  it('offers the line on time keys only and never the punch card', () => {
    renderTab();
    expect(vizNames()).toContain('explore.visualizations.line');
    expect(vizNames()).not.toContain('explore.visualizations.punch');

    pickShow('env');

    expect(vizNames()).not.toContain('explore.visualizations.line');
    expect(screen.getByText('explore.reasons.line')).toBeInTheDocument();
    expect(screen.getByText('explore.reasons.map')).toBeInTheDocument();
  });

  it('offers the donut up to 8 values and says why when a key has more', () => {
    renderTab({
      fields: { env: 'string', model: 'string' },
      stats: { env: { present: 900, distinct: 4 }, model: { present: 900, distinct: 40 } },
    });

    pickShow('env');
    expect(vizNames()).toContain('explore.visualizations.donut');

    pickShow('model');
    expect(vizNames()).not.toContain('explore.visualizations.donut');
    expect(screen.getByText('explore.reasons.donut')).toBeInTheDocument();
  });

  it('keeps the breakdown collapsed until asked, then offers only heatmap and stacked bars', () => {
    renderTab();
    expect(screen.queryByRole('button', { name: /^explore.crossWith:/ })).toBeNull();

    pickCross('explore.dimensions.weekday');

    expect(vizNames()).toEqual(['explore.visualizations.heatmap', 'explore.visualizations.stack']);
    expect(screen.getByText('explore.reasons.breakdown')).toBeInTheDocument();
  });

  it('says the top N of M values are shown when the key has more values than the view draws', () => {
    renderTab({
      fields: { model: 'string' },
      stats: { model: { present: 900, distinct: 40 } },
    });

    pickShow('model');

    expect(screen.getByText('explore.preview.topOf')).toBeInTheDocument();
  });
});

describe('TriggerExploreTab name (BEC-361)', () => {
  beforeEach(() => {
    mocks.usePanes.mockReturnValue({ data: [], isLoading: false });
  });

  it('prefills the name from the sentence until it is edited, with a way back', () => {
    renderTab();
    expect(nameInput()).toHaveValue('explore.autoTitle.by');

    fireEvent.change(nameInput(), { target: { value: 'My pane' } });
    pickShow('explore.dimensions.weekday');
    expect(nameInput()).toHaveValue('My pane');

    fireEvent.click(screen.getByText('explore.nameAuto'));
    expect(nameInput()).toHaveValue('explore.autoTitle.by');
    expect(screen.queryByText('explore.nameAuto')).toBeNull();
  });

  it('pins with the typed name', () => {
    renderTab();
    fireEvent.change(nameInput(), { target: { value: 'My pane' } });
    fireEvent.click(screen.getByText('explore.panes.pin'));

    expect(mocks.createMutate).toHaveBeenCalledWith(
      expect.objectContaining({ name: 'My pane' }),
      expect.anything(),
    );
  });
});

describe('TriggerExploreTab starter templates (BEC-361)', () => {
  beforeEach(() => {
    mocks.usePanes.mockReturnValue({ data: [], isLoading: false });
  });

  it('offers the fixed templates, and Typical week is a Weekday x Hour heatmap', () => {
    renderTab();
    expect(screen.getByText('explore.templates.activityByHour')).toBeInTheDocument();
    expect(screen.getByText('explore.templates.countries')).toBeInTheDocument();

    fireEvent.click(screen.getByText('explore.templates.typicalWeek'));

    expect(liveChart()).toHaveAttribute('data-viz', 'heatmap');
    expect(liveChart()).toHaveAttribute('data-cross', 'hour');
    fireEvent.click(screen.getByText('explore.panes.pin'));
    expect(mocks.createMutate).toHaveBeenCalledWith(
      expect.objectContaining({
        config: expect.objectContaining({ viz: 'heatmap', dimension: 'weekday', cross: 'hour' }),
      }),
      expect.anything(),
    );
  });

  it('derives Top and Sum from the schema: best covered attribute, first number', () => {
    renderTab({
      fields: { env: 'string', model: 'string', cost: 'number' },
      stats: { env: { present: 100, distinct: 3 }, model: { present: 900, distinct: 5 } },
    });

    expect(screen.getByText('explore.templates.top')).toBeInTheDocument();
    fireEvent.click(screen.getByText('explore.templates.sumBy'));

    expect(liveChart()).toHaveAttribute('data-measure', 'sum:cost');
    fireEvent.click(screen.getByText('explore.panes.pin'));
    expect(mocks.createMutate).toHaveBeenCalledWith(
      expect.objectContaining({
        config: expect.objectContaining({ dimension: 'model', measure: 'sum:cost' }),
      }),
      expect.anything(),
    );
  });

  it('offers no derived template without an attribute, and none in edit mode', () => {
    renderTab({ fields: {} });
    expect(screen.queryByText('explore.templates.top')).toBeNull();
    expect(screen.queryByText('explore.templates.sumBy')).toBeNull();

    mocks.usePanes.mockReturnValue({ data: [pane], isLoading: false });
    mocks.searchParams = new URLSearchParams('pane=pane-1');
    renderTab();
    expect(screen.getAllByText('explore.templates.title')).toHaveLength(1);
  });
});

describe('TriggerExploreTab edit and legacy views (BEC-361)', () => {
  const open = (config: Pane['config'], name = 'Old pane') => {
    mocks.usePanes.mockReturnValue({ data: [{ ...pane, name, config }], isLoading: false });
    mocks.searchParams = new URLSearchParams('pane=pane-1');
    renderTab();
  };

  it('lists the kept filters and says they are saved as they are', () => {
    open({ viz: 'bars', dimension: 'env', filters: { env: 'prod', region: 'eu' }, interval: '1d' });

    expect(screen.getByText('explore.filtersKept')).toBeInTheDocument();
    expect(screen.getByText('explore.filtersNote')).toBeInTheDocument();
  });

  it('shows no filter line when the pane has no filters', () => {
    open({ viz: 'bars', dimension: 'env', interval: '1d' });
    expect(screen.queryByText('explore.filtersNote')).toBeNull();
  });

  it('keeps a Line on a non-time key, badged and explained, until something changes', () => {
    open({ viz: 'line', dimension: 'env', interval: '1d' });

    expect(liveChart()).toHaveAttribute('data-viz', 'line');
    expect(screen.getByText('explore.legacy.badge')).toBeInTheDocument();
    expect(screen.getByText('explore.legacy.line')).toBeInTheDocument();
    fireEvent.click(screen.getByText('explore.panes.update'));
    expect(mocks.updateMutate.mock.calls[0][0].data.config.viz).toBe('line');
  });

  it.each([
    ['the measure', () => fireEvent.click(within(measureRow()).getAllByRole('button')[1])],
    ['the key', () => pickShow('explore.dimensions.weekday')],
  ])('takes a legacy Line off Line when %s changes', (_name, change) => {
    mocks.usePanes.mockReturnValue({
      data: [{ ...pane, config: { viz: 'line', dimension: 'env', interval: '1d' } }],
      isLoading: false,
    });
    mocks.searchParams = new URLSearchParams('pane=pane-1');
    renderTab({ fields: { env: 'string', cost: 'number' } });

    change();

    expect(liveChart()).not.toHaveAttribute('data-viz', 'line');
    expect(screen.queryByText('explore.legacy.badge')).toBeNull();
    expect(screen.queryByText('explore.legacy.line')).toBeNull();
  });

  it('takes a legacy Line off Line when another view is picked', () => {
    open({ viz: 'line', dimension: 'env', interval: '1d' });

    fireEvent.click(within(asRow()).getByRole('button', { name: 'explore.visualizations.bars' }));

    expect(liveChart()).toHaveAttribute('data-viz', 'bars');
    expect(screen.queryByText('explore.legacy.badge')).toBeNull();
  });

  it('keeps a legacy Line as it is when its own chip is clicked again', () => {
    open({ viz: 'line', dimension: 'env', interval: '1d' });

    fireEvent.click(within(asRow()).getByRole('button', { name: /explore.visualizations.line/ }));

    expect(screen.getByText('explore.legacy.badge')).toBeInTheDocument();
    expect(screen.getByText('explore.legacy.line')).toBeInTheDocument();
    fireEvent.click(screen.getByText('explore.panes.update'));
    expect(mocks.updateMutate.mock.calls[0][0].data.config).toMatchObject({
      viz: 'line',
      dimension: 'env',
    });
  });

  it('keeps a plain Line on a time key without a legacy badge', () => {
    open({ viz: 'line', dimension: 'hour', interval: '1d' });
    expect(liveChart()).toHaveAttribute('data-viz', 'line');
    expect(screen.queryByText('explore.legacy.badge')).toBeNull();
  });

  it('opens a Punch card as a Weekday then Hour heatmap, and saving converts it', () => {
    open({ viz: 'punchcard', dimension: 'weekday', cross: 'hour', interval: '1d' });

    expect(liveChart()).toHaveAttribute('data-viz', 'heatmap');
    expect(liveChart()).toHaveAttribute('data-cross', 'hour');
    expect(screen.getByText('explore.legacy.punchcard')).toBeInTheDocument();
    expect(vizNames()).not.toContain('explore.visualizations.punch');

    fireEvent.click(screen.getByText('explore.panes.update'));

    expect(mocks.updateMutate.mock.calls[0][0].data.config).toMatchObject({
      viz: 'heatmap',
      dimension: 'weekday',
      cross: 'hour',
    });
  });

  it('offers a Back to Overview link, a danger Delete and Save changes', () => {
    open({ viz: 'bars', dimension: 'env', interval: '1d' });

    expect(screen.getByText('explore.editing')).toBeInTheDocument();
    expect(screen.getByText('explore.backToOverview')).toBeInTheDocument();
    expect(screen.getByText('explore.panes.delete')).toBeInTheDocument();
    expect(screen.getByText('explore.panes.update')).toBeInTheDocument();
    expect(screen.queryByText('explore.panes.pin')).toBeNull();
  });
});

describe('TriggerExploreTab public option', () => {
  const publicBox = () => screen.getByRole('checkbox', { name: 'explore.panes.public.label' });
  const save = () => fireEvent.click(screen.getByRole('button', { name: 'explore.panes.update' }));
  const withConfig = (config: Partial<Pane['config']>, extra: Partial<Pane> = {}): Pane => ({
    ...pane,
    config: { ...pane.config, ...config },
    ...extra,
  });
  const servePane = (served: Pane) =>
    mocks.usePanes.mockReturnValue({ data: [served], isLoading: false });

  beforeEach(() => {
    mocks.searchParams = new URLSearchParams('tab=explore&pane=pane-1');
  });

  it('is hidden when the trigger is not public or the account cannot manage it', () => {
    renderTab();

    expect(
      screen.queryByRole('checkbox', { name: 'explore.panes.public.label' }),
    ).not.toBeInTheDocument();
    expect(screen.queryByText('explore.panes.public.note')).not.toBeInTheDocument();
    save();
    expect(mocks.updateMutate.mock.calls[0][0].data).not.toHaveProperty('public');
  });

  it('is hidden in a free exploration', () => {
    mocks.searchParams = new URLSearchParams('tab=explore');
    renderTab({ canMakePublic: true });

    expect(
      screen.queryByRole('checkbox', { name: 'explore.panes.public.label' }),
    ).not.toBeInTheDocument();
  });

  it('shows an unchecked, enabled checkbox with the note when the pane can be public', () => {
    renderTab({ canMakePublic: true });

    expect(publicBox()).not.toBeChecked();
    expect(publicBox()).toBeEnabled();
    expect(screen.getByText('explore.panes.public.note')).toBeInTheDocument();
  });

  it('sends public: true once checked', () => {
    renderTab({ canMakePublic: true });

    fireEvent.click(publicBox());
    save();

    expect(mocks.updateMutate).toHaveBeenCalledWith(
      { id: 'pane-1', data: { name: 'Line pane', config: pane.config, public: true } },
      expect.anything(),
    );
  });

  it('starts checked on a public pane and sends public: false once unchecked', () => {
    servePane(withConfig({}, { public: true }));
    renderTab({ canMakePublic: true });

    expect(publicBox()).toBeChecked();
    fireEvent.click(publicBox());
    save();

    expect(mocks.updateMutate.mock.calls[0][0].data.public).toBe(false);
  });

  it('sends public: false for a pane that stays private', () => {
    renderTab({ canMakePublic: true });

    save();

    expect(mocks.updateMutate.mock.calls[0][0].data.public).toBe(false);
  });

  it.each([
    ['a filter key', { filters: { _source_ip: '1.2.3.4' } }],
    ['the axis', { dimension: '_geo_city' }],
    ['the cross axis', { cross: '_user_agent' }],
    ['the measure', { measure: 'sum:_size' }],
    ['@country outside a map', { viz: 'bars' as const, dimension: '@country', cross: undefined }],
  ])('is disabled with its reason when %s is a server-generated key', (_label, config) => {
    servePane(withConfig(config));
    renderTab({ canMakePublic: true });

    expect(publicBox()).toBeDisabled();
    expect(publicBox()).not.toBeChecked();
    expect(screen.getByText('explore.panes.public.blocked')).toBeInTheDocument();
    expect(screen.getByText('explore.panes.public.note')).toBeInTheDocument();
  });

  it('keeps a public pane private on save once its config uses a server-generated key', () => {
    servePane(withConfig({ filters: { _source_ip: '1.2.3.4' } }, { public: true }));
    renderTab({ canMakePublic: true });

    expect(publicBox()).toBeDisabled();
    expect(publicBox()).not.toBeChecked();
    save();

    expect(mocks.updateMutate.mock.calls[0][0].data.public).toBe(false);
  });

  it('allows @country as the axis of a map pane', () => {
    servePane({ ...mapPane, id: 'pane-1' });
    renderTab({ canMakePublic: true });

    expect(publicBox()).toBeEnabled();
  });

  it.each([
    [403, 'explore.panes.updateForbidden'],
    [400, 'explore.panes.updateInvalidPublic'],
    [500, 'explore.panes.updateError'],
  ])('maps a %s answer to a readable message', (status, message) => {
    mocks.updateMutate.mockImplementation((_data, options) =>
      options.onError(Object.assign(new Error('failed'), { status })),
    );
    renderTab({ canMakePublic: true });

    fireEvent.click(publicBox());
    save();

    expect(toast.error).toHaveBeenCalledWith(message);
  });

  describe('when publishing is not offered any more', () => {
    it.each([
      ['no manage right, private trigger or switch off', undefined],
      ['explicitly refused', false],
    ])('lets a public pane be made private (%s)', (_label, canMakePublic) => {
      servePane(withConfig({}, { public: true }));
      renderTab({ canMakePublic });

      expect(publicBox()).toBeChecked();
      expect(publicBox()).toBeEnabled();
      expect(screen.getByText('explore.panes.public.unpublishOnly')).toBeInTheDocument();
      expect(screen.queryByText('explore.panes.public.note')).not.toBeInTheDocument();

      fireEvent.click(publicBox());
      save();

      expect(mocks.updateMutate.mock.calls[0][0].data.public).toBe(false);
    });

    it('never offers to publish again once unchecked, and leaves public untouched when kept', () => {
      servePane(withConfig({}, { public: true }));
      renderTab({ canMakePublic: false });

      save();
      expect(mocks.updateMutate.mock.calls[0][0].data).not.toHaveProperty('public');

      fireEvent.click(publicBox());
      expect(publicBox()).not.toBeChecked();
      expect(publicBox()).toBeDisabled();
    });

    it('shows nothing for a private pane', () => {
      renderTab({ canMakePublic: false });

      expect(
        screen.queryByRole('checkbox', { name: 'explore.panes.public.label' }),
      ).not.toBeInTheDocument();
    });
  });

  describe('success message', () => {
    beforeEach(() => {
      mocks.updateMutate.mockImplementation((_data, options) => options.onSuccess());
    });

    it('says the pane is now private when its config became blocked', () => {
      servePane(withConfig({ filters: { _source_ip: '1.2.3.4' } }, { public: true }));
      renderTab({ canMakePublic: true });

      save();

      expect(mocks.updateMutate.mock.calls[0][0].data.public).toBe(false);
      expect(toast.success).toHaveBeenCalledWith('explore.panes.updateMadePrivate');
    });

    it('keeps the plain message when the user unchecks the box', () => {
      servePane(withConfig({}, { public: true }));
      renderTab({ canMakePublic: true });

      fireEvent.click(publicBox());
      save();

      expect(toast.success).toHaveBeenCalledWith('explore.panes.updateSuccess');
    });
  });
});
