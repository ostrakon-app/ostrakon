import { render, screen } from '@testing-library/react';
import React from 'react';
import type { TriggerEvent } from '@/domain/entities/Event';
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
  ChartTable: ({ rows }: { rows: unknown[] }) => (
    <div data-testid="table" data-count={rows.length} />
  ),
  DonutChart: ({ data }: { data: unknown[] }) => (
    <div data-testid="donut" data-count={data.length} />
  ),
  Heatmap: ({ columns, rows }: { columns: string[]; rows: unknown[] }) => (
    <div data-testid="heatmap" data-columns={columns.length} data-rows={rows.length} />
  ),
  LineChart: ({ data }: { data: unknown[] }) => <div data-testid="line" data-count={data.length} />,
  Punchcard: ({ rows }: { rows: unknown[] }) => (
    <div data-testid="punchcard" data-count={rows.length} />
  ),
  StackedBars: ({ series, data }: { series: unknown[]; data: unknown[] }) => (
    <div data-testid="stack" data-series={series.length} data-count={data.length} />
  ),
}));

const geoMocks = vi.hoisted(() => ({ useGeoStats: vi.fn() }));

vi.mock('@/presentation/hooks/useGeoStats', () => ({ useGeoStats: geoMocks.useGeoStats }));

vi.mock('@/presentation/components/features/GeoMap', () => ({
  GeoMap: () => <div data-testid="geo-map" />,
}));

vi.mock('@/presentation/components/ui/charts/chartTheme', () => ({
  CHART_SERIES_COLORS: ['var(--color-primary)', 'var(--color-info)'],
}));

const makeEvent = (metadata: Record<string, unknown>, hour = 10): TriggerEvent => ({
  time: new Date(2026, 0, 1, hour).toISOString(),
  triggerId: 'trigger-1',
  metadata,
});

const config = (overrides: Partial<PaneConfig>): PaneConfig => ({
  viz: 'bars',
  dimension: 'env',
  range: '24h',
  interval: '1h',
  ...overrides,
});

const events: TriggerEvent[] = [
  makeEvent({ env: 'prod', region: 'eu' }),
  makeEvent({ env: 'prod', region: 'us' }),
  makeEvent({ env: 'dev', region: 'eu' }),
];

describe('PaneChart', () => {
  it('shows the loading message', () => {
    render(<PaneChart events={[]} config={config({})} isLoading />);
    expect(screen.getByText('explore.loading')).toBeInTheDocument();
  });

  it('shows the empty message when there are no events', () => {
    render(<PaneChart events={[]} config={config({})} />);
    expect(screen.getByText('explore.noValues')).toBeInTheDocument();
  });

  it('renders bars for the bars viz', () => {
    render(<PaneChart events={events} config={config({ viz: 'bars' })} />);
    expect(screen.getByTestId('bars')).toHaveAttribute('data-count', '2');
  });

  it('shows country names, not ISO codes, for the @country dimension', () => {
    const located = [
      makeEvent({ _geo_country: 'FR' }),
      makeEvent({ _geo_country: 'FR' }),
      makeEvent({ _geo_country: 'DE' }),
    ];
    render(<PaneChart events={located} config={config({ viz: 'bars', dimension: '@country' })} />);
    expect(screen.getByTestId('bars')).toHaveAttribute(
      'data-labels',
      JSON.stringify(['France', 'Germany']),
    );
  });

  it('renders cols as bars', () => {
    render(<PaneChart events={events} config={config({ viz: 'cols' })} />);
    expect(screen.getByTestId('bars')).toBeInTheDocument();
  });

  it('renders a donut', () => {
    render(<PaneChart events={events} config={config({ viz: 'donut' })} />);
    expect(screen.getByTestId('donut')).toBeInTheDocument();
  });

  it('renders a table', () => {
    render(<PaneChart events={events} config={config({ viz: 'table' })} />);
    expect(screen.getByTestId('table')).toHaveAttribute('data-count', '2');
  });

  it('renders a line chart', () => {
    render(<PaneChart events={events} config={config({ viz: 'line' })} />);
    expect(screen.getByTestId('line')).toBeInTheDocument();
  });

  it('renders a punch card with seven weekday rows', () => {
    render(<PaneChart events={events} config={config({ viz: 'punchcard' })} />);
    expect(screen.getByTestId('punchcard')).toHaveAttribute('data-count', '7');
  });

  it('renders a heatmap when a cross dimension is set', () => {
    render(
      <PaneChart
        events={events}
        config={config({ viz: 'heatmap', dimension: 'env', cross: 'region' })}
      />,
    );
    expect(screen.getByTestId('heatmap')).toHaveAttribute('data-columns', '2');
    expect(screen.getByTestId('heatmap')).toHaveAttribute('data-rows', '2');
  });

  it('falls back to bars for a heatmap without a cross dimension', () => {
    render(<PaneChart events={events} config={config({ viz: 'heatmap' })} />);
    expect(screen.getByTestId('bars')).toBeInTheDocument();
  });

  it('keeps all 24 hours on a builtin heatmap axis', () => {
    const hourly = Array.from({ length: 24 }, (_, hour) =>
      makeEvent({ env: 'prod', region: 'eu' }, hour),
    );
    render(
      <PaneChart
        events={hourly}
        config={config({ viz: 'heatmap', dimension: 'hour', cross: 'region' })}
      />,
    );
    expect(screen.getByTestId('heatmap')).toHaveAttribute('data-columns', '24');
  });

  it('adds an "other" series to a stack instead of dropping the tail', () => {
    const many = Array.from({ length: 7 }, (_, index) =>
      makeEvent({ env: 'prod', region: `r${index}` }),
    );
    render(
      <PaneChart
        events={many}
        config={config({ viz: 'stack', dimension: 'env', cross: 'region' })}
      />,
    );
    // 5 top series + the aggregated "other" series.
    expect(screen.getByTestId('stack')).toHaveAttribute('data-series', '6');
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
          events={[]}
          config={config({ viz: 'map', range: '7d', filters: { env: 'prod' } })}
          scope={{ type: 'trigger', id: 't1' }}
        />,
      );
      expect(screen.getByTestId('geo-map')).toBeInTheDocument();
      expect(geoMocks.useGeoStats).toHaveBeenCalledWith('trigger', 't1', {
        from: 'now-168h',
        filter: '{"env":"prod"}',
      });
    });

    it('queries the group geo scope for a group pane', () => {
      render(
        <PaneChart
          events={events}
          config={config({ viz: 'map' })}
          scope={{ type: 'group', id: 'g1' }}
        />,
      );
      expect(geoMocks.useGeoStats).toHaveBeenCalledWith('group', 'g1', {
        from: 'now-24h',
        filter: undefined,
      });
    });
  });
});
