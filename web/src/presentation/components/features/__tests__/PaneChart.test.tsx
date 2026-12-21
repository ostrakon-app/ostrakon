import { render, screen } from '@testing-library/react';
import React from 'react';
import type { BreakdownBucket, BreakdownPair, ScopedBreakdown } from '@/domain/entities/Event';
import type { PaneConfig } from '@/domain/entities/Pane';
import { PaneChart } from '../PaneChart';

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, options?: Record<string, unknown>) =>
      options && 'hour' in options ? `${options.hour}h` : key,
    i18n: { language: 'en' },
  }),
}));

vi.mock('@/presentation/components/ui/charts', () => ({
  Bars: ({ data }: { data: unknown[] }) => (
    <div
      data-testid="bars"
      data-count={data.length}
      data-labels={JSON.stringify(data.map((bucket) => (bucket as { label: string }).label))}
    />
  ),
  ChartTable: ({
    rows,
    eventsLabel,
    formatValue,
  }: {
    rows: Array<{ value: number; share: string }>;
    eventsLabel: string;
    formatValue?: (value: number) => string;
  }) => (
    <div
      data-testid="table"
      data-count={rows.length}
      data-figure-label={eventsLabel}
      data-values={JSON.stringify(rows.map((row) => (formatValue ? formatValue(row.value) : row.value)))}
      data-shares={JSON.stringify(rows.map((row) => row.share))}
    />
  ),
  DonutChart: ({ data, centerValue }: { data: Array<{ label: string; value: number }>; centerValue: string }) => (
    <div
      data-testid="donut"
      data-count={data.length}
      data-center={centerValue}
      data-values={JSON.stringify(data.map((slice) => [slice.label, slice.value]))}
    />
  ),
  Heatmap: ({ columns, rows }: { columns: string[]; rows: unknown[] }) => (
    <div data-testid="heatmap" data-columns={columns.length} data-rows={rows.length} />
  ),
  LineChart: ({ data }: { data: unknown[] }) => <div data-testid="line" data-count={data.length} />,
  Punchcard: ({ rows }: { rows: unknown[] }) => (
    <div data-testid="punchcard" data-count={rows.length} />
  ),
  StackedBars: ({
    series,
    data,
  }: {
    series: unknown[];
    data: Array<Record<string, unknown>>;
  }) => (
    <div
      data-testid="stack"
      data-series={series.length}
      data-count={data.length}
      data-other={JSON.stringify(data.map((row) => row.other))}
    />
  ),
}));

const geoMocks = vi.hoisted(() => ({ useGeoStats: vi.fn() }));
const paneMocks = vi.hoisted(() => ({ usePaneBreakdown: vi.fn(), usePublicPaneBreakdown: vi.fn() }));

vi.mock('@/presentation/hooks/useGeoStats', () => ({ useGeoStats: geoMocks.useGeoStats }));
vi.mock('@/presentation/hooks/usePanes', () => ({
  usePaneBreakdown: paneMocks.usePaneBreakdown,
  usePublicPaneBreakdown: paneMocks.usePublicPaneBreakdown,
}));

vi.mock('@/presentation/components/features/GeoMap', () => ({
  GeoMap: () => <div data-testid="geo-map" />,
}));

vi.mock('@/presentation/components/ui/charts/chartTheme', () => ({
  CHART_SERIES_COLORS: ['var(--color-primary)', 'var(--color-info)'],
}));

const config = (overrides: Partial<PaneConfig>): PaneConfig => ({
  viz: 'bars',
  dimension: 'env',
  range: '24h',
  interval: '1h',
  ...overrides,
});

const breakdown = (
  buckets: BreakdownBucket[],
  overrides: Partial<ScopedBreakdown> = {},
): ScopedBreakdown => ({
  dimension: 'env',
  cross: null,
  total: buckets.reduce((sum, bucket) => sum + bucket.count, 0),
  buckets,
  pairs: [],
  skippedTriggerIds: [],
  truncated: false,
  ...overrides,
});

const crossBreakdown = (pairs: BreakdownPair[]): ScopedBreakdown => ({
  dimension: 'env',
  cross: 'region',
  total: 0,
  buckets: [],
  pairs,
  skippedTriggerIds: [],
  truncated: false,
});

const serve = (data: ScopedBreakdown | undefined, isLoading = false) =>
  paneMocks.usePaneBreakdown.mockReturnValue({ breakdown: data, isLoading });

const envs = breakdown([
  { key: 'prod', count: 2 },
  { key: 'dev', count: 1 },
]);

const scope = { type: 'group' as const, id: 'g1' };

describe('PaneChart', () => {
  beforeEach(() => {
    paneMocks.usePaneBreakdown.mockReset();
    paneMocks.usePublicPaneBreakdown.mockReset();
    paneMocks.usePublicPaneBreakdown.mockReturnValue({
      breakdown: undefined,
      isLoading: false,
      error: null,
    });
    geoMocks.useGeoStats.mockReset();
    serve(envs);
  });

  it('reads its figures from the breakdown of its scope and config', () => {
    const paneConfig = config({ viz: 'bars' });
    render(<PaneChart config={paneConfig} scope={scope} />);
    expect(paneMocks.usePaneBreakdown).toHaveBeenCalledWith(scope, paneConfig, undefined);
  });

  it('hands the page window to the breakdown', () => {
    const pageWindow = { from: 'now-168h' };
    const paneConfig = config({ viz: 'bars', range: undefined });
    render(<PaneChart config={paneConfig} scope={scope} pageWindow={pageWindow} />);
    expect(paneMocks.usePaneBreakdown).toHaveBeenCalledWith(scope, paneConfig, pageWindow);
  });


  it('shows the loading message', () => {
    serve(undefined, true);
    render(<PaneChart config={config({})} scope={scope} />);
    expect(screen.getByText('explore.loading')).toBeInTheDocument();
  });

  it('shows the empty message when there is nothing to count', () => {
    serve(breakdown([]));
    render(<PaneChart config={config({})} scope={scope} />);
    expect(screen.getByText('explore.noValues')).toBeInTheDocument();
  });

  it('flags a truncated scope with a badge whose tooltip states the cap', () => {
    serve({ ...envs, truncated: true });
    render(<PaneChart config={config({ viz: 'bars' })} scope={scope} />);
    const badge = screen.getByText('explore.partial.badge');
    expect(badge).toHaveAttribute('title', 'explore.partial.tooltip');
    expect(screen.getByTestId('bars')).toBeInTheDocument();
  });

  it('shows no partial badge when the scope was fully counted', () => {
    render(<PaneChart config={config({ viz: 'bars' })} scope={scope} />);
    expect(screen.queryByText('explore.partial.badge')).not.toBeInTheDocument();
  });

  it('renders bars for the bars viz', () => {
    render(<PaneChart config={config({ viz: 'bars' })} scope={scope} />);
    expect(screen.getByTestId('bars')).toHaveAttribute('data-count', '2');
  });

  it('labels the builtin hours and weekdays the server numbers', () => {
    serve(
      breakdown([
        { key: '18', count: 2 },
        { key: '9', count: 1 },
      ]),
    );
    render(<PaneChart config={config({ viz: 'bars', dimension: 'hour' })} scope={scope} />);
    expect(screen.getByTestId('bars')).toHaveAttribute('data-labels', JSON.stringify(['09h', '18h']));
  });

  it('shows country names, not ISO codes, for the @country dimension', () => {
    serve(
      breakdown([
        { key: 'FR', count: 2 },
        { key: 'DE', count: 1 },
      ]),
    );
    render(<PaneChart config={config({ viz: 'bars', dimension: '@country' })} scope={scope} />);
    expect(screen.getByTestId('bars')).toHaveAttribute(
      'data-labels',
      JSON.stringify(['France', 'Germany']),
    );
  });

  it('renders cols as bars', () => {
    render(<PaneChart config={config({ viz: 'cols' })} scope={scope} />);
    expect(screen.getByTestId('bars')).toBeInTheDocument();
  });

  it('renders a donut whose "other" slice and center are exact, not those of the shown values', () => {
    // 6 values shown, 40 more events beyond the server limit.
    const values = Array.from({ length: 6 }, (_, index) => ({ key: `v${index}`, count: 10 - index }));
    const shown = values.reduce((sum, bucket) => sum + bucket.count, 0);
    serve(breakdown(values, { total: shown + 40 }));

    render(<PaneChart config={config({ viz: 'donut' })} scope={scope} />);

    const donut = screen.getByTestId('donut');
    expect(donut).toHaveAttribute('data-count', '6'); // 5 slices + other
    expect(donut).toHaveAttribute('data-center', (shown + 40).toLocaleString());
    const slices = JSON.parse(donut.getAttribute('data-values') ?? '[]') as Array<[string, number]>;
    expect(slices[5]).toEqual(['explore.other', 5 + 40]);
  });

  it('renders a table', () => {
    render(<PaneChart config={config({ viz: 'table' })} scope={scope} />);
    expect(screen.getByTestId('table')).toHaveAttribute('data-count', '2');
  });

  it('renders a line chart', () => {
    render(<PaneChart config={config({ viz: 'line' })} scope={scope} />);
    expect(screen.getByTestId('line')).toBeInTheDocument();
  });

  it('renders a punch card with seven weekday rows', () => {
    serve({
      ...crossBreakdown([{ key: '1', crossKey: '9', count: 3 }]),
      dimension: 'weekday',
      cross: 'hour',
    });
    render(<PaneChart config={config({ viz: 'punchcard' })} scope={scope} />);
    expect(screen.getByTestId('punchcard')).toHaveAttribute('data-count', '7');
  });

  it('renders a heatmap when a cross dimension is set', () => {
    serve(
      crossBreakdown([
        { key: 'prod', crossKey: 'eu', count: 1 },
        { key: 'prod', crossKey: 'us', count: 1 },
        { key: 'dev', crossKey: 'eu', count: 1 },
      ]),
    );
    render(
      <PaneChart
        config={config({ viz: 'heatmap', dimension: 'env', cross: 'region' })}
        scope={scope}
      />,
    );
    expect(screen.getByTestId('heatmap')).toHaveAttribute('data-columns', '2');
    expect(screen.getByTestId('heatmap')).toHaveAttribute('data-rows', '2');
  });

  it('falls back to bars for a heatmap without a cross dimension', () => {
    render(<PaneChart config={config({ viz: 'heatmap' })} scope={scope} />);
    expect(screen.getByTestId('bars')).toBeInTheDocument();
  });

  it('keeps all 24 hours on a builtin heatmap axis', () => {
    serve({
      ...crossBreakdown(
        Array.from({ length: 24 }, (_, hour) => ({ key: String(hour), crossKey: 'eu', count: 1 })),
      ),
      dimension: 'hour',
    });
    render(
      <PaneChart
        config={config({ viz: 'heatmap', dimension: 'hour', cross: 'region' })}
        scope={scope}
      />,
    );
    expect(screen.getByTestId('heatmap')).toHaveAttribute('data-columns', '24');
  });

  it('adds an "other" series to a stack instead of dropping the tail', () => {
    serve(
      crossBreakdown(Array.from({ length: 7 }, (_, index) => ({ key: 'prod', crossKey: `r${index}`, count: 1 }))),
    );
    render(
      <PaneChart
        config={config({ viz: 'stack', dimension: 'env', cross: 'region' })}
        scope={scope}
      />,
    );
    // 5 top series + the aggregated "other" series.
    expect(screen.getByTestId('stack')).toHaveAttribute('data-series', '6');
    expect(screen.getByTestId('stack')).toHaveAttribute('data-other', JSON.stringify([2]));
  });

  it('counts the cross values the server gathered (null key) in the stack "other"', () => {
    serve(
      crossBreakdown([
        { key: 'prod', crossKey: 'eu', count: 4 },
        { key: 'prod', crossKey: null, count: 3 },
      ]),
    );
    render(
      <PaneChart
        config={config({ viz: 'stack', dimension: 'env', cross: 'region' })}
        scope={scope}
      />,
    );
    expect(screen.getByTestId('stack')).toHaveAttribute('data-series', '2');
    expect(screen.getByTestId('stack')).toHaveAttribute('data-other', JSON.stringify([3]));
  });

  describe('map', () => {
    beforeEach(() => {
      geoMocks.useGeoStats.mockReset();
      geoMocks.useGeoStats.mockReturnValue({
        data: { countries: { FR: 1 }, cities: [] },
        isLoading: false,
        isError: false,
      });
    });

    it('queries the trigger geo scope with the pane range and filters', () => {
      render(
        <PaneChart
          config={config({ viz: 'map', range: '7d', filters: { env: 'prod' } })}
          scope={{ type: 'trigger', id: 't1' }}
        />,
      );
      expect(screen.getByTestId('geo-map')).toBeInTheDocument();
      expect(geoMocks.useGeoStats).toHaveBeenCalledWith(
        'trigger',
        't1',
        { from: 'now-168h', filter: '{"env":"prod"}' },
        false,
      );
    });

    it('reads the map over the page window unless the pane has its own range', () => {
      const pageWindow = { from: 'now-168h', to: '2026-01-02T00:00:00.000Z' };
      const { rerender } = render(
        <PaneChart
          config={config({ viz: 'map', range: undefined })}
          scope={{ type: 'trigger', id: 't1' }}
          pageWindow={pageWindow}
        />,
      );
      expect(geoMocks.useGeoStats).toHaveBeenLastCalledWith(
        'trigger',
        't1',
        { ...pageWindow, filter: undefined },
        false,
      );
      rerender(
        <PaneChart
          config={config({ viz: 'map', range: '1h' })}
          scope={{ type: 'trigger', id: 't1' }}
          pageWindow={pageWindow}
        />,
      );
      expect(geoMocks.useGeoStats).toHaveBeenLastCalledWith(
        'trigger',
        't1',
        { from: 'now-1h', filter: undefined },
        false,
      );
    });

    it('queries the group geo scope for a group pane', () => {
      render(<PaneChart config={config({ viz: 'map' })} scope={{ type: 'group', id: 'g1' }} />);
      expect(geoMocks.useGeoStats).toHaveBeenCalledWith(
        'group',
        'g1',
        { from: 'now-24h', filter: undefined },
        false,
      );
    });
  });

  describe('sum measure (BEC-312)', () => {
    const summed = breakdown(
      [
        { key: 'BEC-1', count: 3, value: 0.30000000000000004 },
        { key: 'BEC-2', count: 1, value: 0.125 },
      ],
      { measure: 'sum:cost_usd', totalValue: 0.425 },
    );

    it('draws the sums, formatted with decimals, with the share of the exact sum', () => {
      serve(summed);
      render(<PaneChart config={config({ viz: 'table', measure: 'sum:cost_usd' })} scope={scope} />);

      const table = screen.getByTestId('table');
      expect(table).toHaveAttribute('data-values', JSON.stringify(['0.3', '0.125']));
      expect(table).toHaveAttribute('data-shares', JSON.stringify(['71%', '29%']));
      expect(table).toHaveAttribute('data-figure-label', 'explore.table.sum');
    });

    it('keeps counting events without a measure', () => {
      render(<PaneChart config={config({ viz: 'table' })} scope={scope} />);

      const table = screen.getByTestId('table');
      expect(table).toHaveAttribute('data-values', JSON.stringify([2, 1]));
      expect(table).toHaveAttribute('data-figure-label', 'explore.table.events');
    });

    it('centers the donut on the exact sum and adds no phantom "other" slice', () => {
      serve(summed);
      render(<PaneChart config={config({ viz: 'donut', measure: 'sum:cost_usd' })} scope={scope} />);

      const donut = screen.getByTestId('donut');
      expect(donut).toHaveAttribute('data-center', '0.425');
      expect(donut).toHaveAttribute('data-count', '2');
    });
  });

  describe('public source', () => {
    const publicSource = { type: 'public' as const, paneId: 'pane-9', triggerId: 'trigger-9' };

    it('reads the public pane data and never the signed-in breakdown', () => {
      paneMocks.usePublicPaneBreakdown.mockReturnValue({
        breakdown: breakdown([{ key: 'staging', count: 5 }]),
        isLoading: false,
        error: null,
      });
      const paneConfig = config({ viz: 'bars' });
      const pageWindow = { from: 'now-168h' };

      render(<PaneChart config={paneConfig} source={publicSource} pageWindow={pageWindow} />);

      expect(paneMocks.usePublicPaneBreakdown).toHaveBeenCalledWith('pane-9', paneConfig, pageWindow);
      expect(paneMocks.usePaneBreakdown).toHaveBeenCalledWith(undefined, paneConfig, pageWindow);
      expect(screen.getByTestId('bars')).toHaveAttribute('data-labels', '["staging"]');
    });

    it('keeps the public hook idle on the signed-in source', () => {
      render(<PaneChart config={config({ viz: 'bars' })} scope={scope} />);

      expect(paneMocks.usePublicPaneBreakdown).toHaveBeenCalledWith(
        undefined,
        expect.anything(),
        undefined,
      );
      expect(screen.getByTestId('bars')).toBeInTheDocument();
    });

    it('reads the map of a public pane from the public geo endpoint of its trigger', () => {
      geoMocks.useGeoStats.mockReturnValue({
        data: { countries: { FR: 1 }, cities: [] },
        error: null,
        isLoading: false,
        isError: false,
      });

      render(
        <PaneChart
          config={config({ viz: 'map', dimension: '@country' })}
          source={publicSource}
          pageWindow={{ from: 'now-24h' }}
        />,
      );

      expect(screen.getByTestId('geo-map')).toBeInTheDocument();
      expect(geoMocks.useGeoStats).toHaveBeenCalledWith(
        'trigger',
        'trigger-9',
        expect.objectContaining({ from: 'now-24h' }),
        true,
      );
    });

    it('says so when the per-IP limit answers 429', () => {
      paneMocks.usePublicPaneBreakdown.mockReturnValue({
        breakdown: undefined,
        isLoading: false,
        error: Object.assign(new Error('Too many'), { status: 429 }),
      });

      render(<PaneChart config={config({ viz: 'bars' })} source={publicSource} />);

      expect(screen.getByText('explore.public.rateLimited')).toBeInTheDocument();
      expect(screen.queryByText('explore.noValues')).not.toBeInTheDocument();
    });

    it('explains the 30-day limit when the API refuses the window with a 400', () => {
      paneMocks.usePublicPaneBreakdown.mockReturnValue({
        breakdown: undefined,
        isLoading: false,
        error: Object.assign(new Error('bad window'), { status: 400 }),
      });

      render(<PaneChart config={config({ viz: 'bars' })} source={publicSource} />);

      expect(screen.getByText('explore.public.invalidWindow')).toBeInTheDocument();
      expect(screen.queryByText('explore.public.error')).not.toBeInTheDocument();
    });

    it('shows a plain error for any other failure', () => {
      paneMocks.usePublicPaneBreakdown.mockReturnValue({
        breakdown: undefined,
        isLoading: false,
        error: Object.assign(new Error('boom'), { status: 500 }),
      });

      render(<PaneChart config={config({ viz: 'bars' })} source={publicSource} />);

      expect(screen.getByText('explore.public.error')).toBeInTheDocument();
    });
  });
});
