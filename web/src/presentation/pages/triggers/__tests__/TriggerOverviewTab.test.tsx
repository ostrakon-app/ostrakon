import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import type { Pane } from '@/domain/entities/Pane';
import type { TriggerWithStats } from '@/domain/entities/Trigger';
import { TriggerOverviewTab } from '../TriggerOverviewTab';

const mocks = vi.hoisted(() => ({
  usePinnedPanes: vi.fn(),
  usePaneEvents: vi.fn(),
  onTimeRangeChange: vi.fn(),
  onIntervalChange: vi.fn(),
  onChartTypeChange: vi.fn(),
  onCustomDateRangeChange: vi.fn(),
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock('react-router-dom', () => ({
  Link: ({ to, children }: { to: string; children: React.ReactNode }) => (
    <a href={to}>{children}</a>
  ),
  useNavigate: () => vi.fn(),
}));

vi.mock('@/presentation/hooks/usePanes', () => ({
  usePinnedPanes: mocks.usePinnedPanes,
  usePaneEvents: mocks.usePaneEvents,
}));

vi.mock('@/presentation/components/ui', () => ({
  Badge: ({ children }: { children: React.ReactNode }) => <span>{children}</span>,
  Skeleton: () => <div data-testid="skeleton" />,
}));

vi.mock('@/presentation/components/features/PaneChart', () => ({
  PaneChart: () => <div data-testid="pane-chart" />,
}));

vi.mock('@/presentation/components/features/StatsChart', () => ({
  StatsChart: ({
    data,
    height,
  }: {
    data: { bucket: string; count: number }[];
    height?: number;
  }) => (
    <div
      data-testid="stats-chart"
      data-height={height}
      data-points={data.length}
      data-counts={JSON.stringify(data.map((point) => point.count))}
    />
  ),
}));

vi.mock('@/presentation/components/ui/ChartTypeToggle', () => ({
  ChartTypeToggle: () => <div data-testid="chart-type-toggle" />,
}));

vi.mock('@/presentation/components/ui/KpiCard', () => ({
  KpiCard: ({ label }: { label: string }) => <div>{label}</div>,
}));

const trigger: TriggerWithStats = {
  id: 'trigger-1',
  name: 'Deploys',
  slug: 'deploys',
  color: null,
  tags: [],
  accountId: 'acc-1',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'click',
  maxBatchSize: null,
  totalEvents: 42,
  groupId: null,
  count: 7,
  trend: [],
  buckets: [{ time: '2026-01-01T10:00:00Z', count: 3 }],
  totalTriggers: '1',
  colorClass: '',
  bgClass: '',
  strokeColor: '',
  icon: '',
};

const triggerPane: Pane = {
  id: 'pane-1',
  accountId: 'acc-1',
  scopeType: 'trigger',
  scopeId: 'trigger-1',
  name: 'Trigger pane',
  config: { viz: 'bars', dimension: 'hour', range: '24h', interval: '1h' },
  pinned: true,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

const otherPane: Pane = {
  ...triggerPane,
  id: 'pane-2',
  scopeId: 'trigger-2',
  name: 'Other pane',
};

const renderTab = ({ trigger: tabTrigger = trigger }: { trigger?: TriggerWithStats } = {}) =>
  render(
    <TriggerOverviewTab
      trigger={tabTrigger}
      isLoading={false}
      totalCount={7}
      timeRange="24h"
      onTimeRangeChange={mocks.onTimeRangeChange}
      chartFrom="now-24h"
      interval="1h"
      intervalOptions={['1h', '6h', '12h', '1d', '7d', '30d']}
      onIntervalChange={mocks.onIntervalChange}
      chartType="bar"
      onChartTypeChange={mocks.onChartTypeChange}
      customDateRange={null}
      onCustomDateRangeChange={mocks.onCustomDateRangeChange}
      formatBucket={(bucket) => bucket}
      formatDate={(date) => String(date)}
    />,
  );

beforeEach(() => {
  vi.clearAllMocks();
  vi.useRealTimers();
  mocks.usePinnedPanes.mockReturnValue({ data: [triggerPane], isLoading: false, isError: false });
  mocks.usePaneEvents.mockReturnValue({ events: [], isLoading: false });
});

describe('TriggerOverviewTab', () => {
  it('renders the chart title with the range and its params', () => {
    renderTab();

    expect(screen.getByText('overview.chart.titleRange')).toBeInTheDocument();
    expect(screen.getByText('overview.chart.params')).toBeInTheDocument();
    expect(screen.getByTestId('stats-chart')).toHaveAttribute('data-height', '150');
  });

  it('zero-fills the whole window around the returned buckets', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-01-01T21:30:00Z'));

    renderTab({
      trigger: {
        ...trigger,
        buckets: [{ time: '2026-01-01T20:00:00Z', count: 3 }],
      },
    });

    const chart = screen.getByTestId('stats-chart');
    expect(chart).toHaveAttribute('data-points', '24');

    const counts = JSON.parse(chart.getAttribute('data-counts') ?? '[]') as number[];
    expect(counts.filter((count) => count > 0)).toEqual([3]);
    // 22:00 the previous day is slot 0, so 20:00 is the second-to-last slot.
    expect(counts[counts.length - 2]).toBe(3);
  });

  it('wires the inline range and interval selects', () => {
    renderTab();

    fireEvent.change(screen.getByLabelText('overview.chart.range'), {
      target: { value: '7d' },
    });
    expect(mocks.onTimeRangeChange).toHaveBeenCalledWith('7d');

    fireEvent.change(screen.getByLabelText('overview.chart.interval'), {
      target: { value: '1d' },
    });
    expect(mocks.onIntervalChange).toHaveBeenCalledWith('1d');
  });

  it('renders only the pinned panes of this trigger', () => {
    mocks.usePinnedPanes.mockReturnValue({
      data: [triggerPane, otherPane],
      isLoading: false,
      isError: false,
    });

    renderTab();

    expect(screen.getByText('Trigger pane')).toBeInTheDocument();
    expect(screen.queryByText('Other pane')).not.toBeInTheDocument();
  });

  it('links the empty state to the explore tab', () => {
    mocks.usePinnedPanes.mockReturnValue({ data: [], isLoading: false, isError: false });

    renderTab();

    expect(screen.getByText('overview.panes.empty').closest('a')).toHaveAttribute(
      'href',
      '/trigger/trigger-1?tab=explore',
    );
  });
});
