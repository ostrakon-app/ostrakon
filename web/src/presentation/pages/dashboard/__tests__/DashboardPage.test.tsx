import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import '@/shared/i18n';
import type { TriggerWithStats } from '@/domain/entities/Trigger';
import type { DashboardGroupRow } from '@/domain/models/dashboardModel';
import { DashboardPage } from '../DashboardPage';

const mocks = vi.hoisted(() => ({
  viewModel: vi.fn(),
  openCreateTrigger: vi.fn(),
  setTimeRange: vi.fn(),
  setChartType: vi.fn(),
  setInterval: vi.fn(),
  setCustomRange: vi.fn(),
  refetchChart: vi.fn(),
}));

vi.mock('@/presentation/viewModels/useDashboardViewModel', () => ({
  useDashboardViewModel: mocks.viewModel,
}));

vi.mock('@/presentation/hooks', () => ({
  useCreateTriggerModal: () => ({ open: mocks.openCreateTrigger }),
}));

vi.mock('@/presentation/components/features/CreateGroupModal', () => ({
  CreateGroupModal: () => null,
}));

vi.mock('@/presentation/components/ui/charts', () => ({
  StackedBars: ({
    chartType,
    data,
  }: {
    chartType?: string;
    data: unknown[];
  }) => <div data-testid="stacked-bars" data-chart-type={chartType} data-count={data.length} />,
}));

const trigger: TriggerWithStats = {
  id: 't1',
  name: 'nas-cron',
  slug: null,
  color: null,
  tags: [],
  accountId: 'account-1',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'both',
  maxBatchSize: null,
  totalEvents: 42,
  groupId: null,
  count: 4,
  trend: [1, 2, 1],
  buckets: [],
  totalTriggers: '4',
  colorClass: '',
  bgClass: '',
  strokeColor: '#60a5fa',
  icon: 'bolt',
};

const groupRow: DashboardGroupRow = {
  group: null,
  label: 'Ungrouped',
  color: 'var(--color-primary)',
  icon: null,
  count24h: 4,
  totalEvents: 42,
  triggers: [
    {
      trigger,
      count24h: 4,
      trend12h: [1, 2, 1],
      lastEventAt: null,
    },
  ],
};

const baseControls = () => ({
  timeRange: '24h' as const,
  setTimeRange: mocks.setTimeRange,
  customRange: null as { from: Date; to: Date } | null,
  setCustomRange: mocks.setCustomRange,
  interval: '1h' as const,
  setInterval: mocks.setInterval,
  chartType: 'bar' as const,
  setChartType: mocks.setChartType,
  minInterval: '30m' as const,
  intervalOptions: ['30m', '1h', '6h'],
  queryParams: { from: 'now-24h', interval: '1h' },
});

const baseViewModel = () => ({
  triggers: [trigger],
  groups: [{ id: 'g1' }, { id: 'g2' }],
  isLoading: false,
  error: null,
  refetch: vi.fn(),
  kpis: { eventsToday: 12, activeTriggers: 1, busiestToday: 'nas-cron', busiestCount: 9 },
  eventsPerMinute: 3,
  chart: {
    data: [{ label: '14:00', __ungrouped__: 4 }],
    series: [{ key: '__ungrouped__', label: 'Ungrouped', color: 'var(--color-primary)' }],
  },
  isChartLoading: false,
  chartError: null,
  refetchChart: mocks.refetchChart,
  controls: baseControls(),
  chartWindowLabel: 'Last 24 hours · hourly',
  intervalUnit: 'hour',
  groupRows: [groupRow],
  feed: [],
  handleTrigger: vi.fn(),
});

const renderPage = () =>
  render(
    <MemoryRouter>
      <DashboardPage />
    </MemoryRouter>,
  );

describe('DashboardPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.viewModel.mockReturnValue(baseViewModel());
  });

  it('renders the chart range, interval and type controls', () => {
    renderPage();

    expect(screen.getByRole('combobox', { name: 'Time range' })).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Interval' })).toBeInTheDocument();
    expect(screen.getByRole('radiogroup', { name: 'Chart type' })).toBeInTheDocument();
    expect(screen.getByText('Events per hour')).toBeInTheDocument();
    expect(screen.getByText('Last 24 hours · hourly')).toBeInTheDocument();
  });

  it('forwards a range change to the view model', () => {
    renderPage();

    fireEvent.click(screen.getByRole('combobox', { name: 'Time range' }));
    fireEvent.click(screen.getByRole('option', { name: '7d' }));

    expect(mocks.setTimeRange).toHaveBeenCalledWith('7d');
  });

  it('wires the selected chart type into the chart', () => {
    renderPage();

    expect(screen.getByTestId('stacked-bars')).toHaveAttribute('data-chart-type', 'bar');
    fireEvent.click(screen.getByRole('radio', { name: 'Line' }));

    expect(mocks.setChartType).toHaveBeenCalledWith('line');
  });

  it('shows the custom date inputs only for a custom range', () => {
    const { rerender } = renderPage();
    expect(screen.queryByLabelText('From')).not.toBeInTheDocument();

    mocks.viewModel.mockReturnValue({
      ...baseViewModel(),
      controls: {
        ...baseControls(),
        timeRange: 'custom',
        customRange: { from: new Date('2026-11-08'), to: new Date('2026-11-15') },
      },
    });
    rerender(
      <MemoryRouter>
        <DashboardPage />
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole('combobox', { name: 'Time range' }));

    expect(screen.getByLabelText('From')).toHaveValue('2026-11-08');
    expect(screen.getByLabelText('To')).toHaveValue('2026-11-15');
  });

  it('keeps the chart body behind a skeleton while its window loads', () => {
    mocks.viewModel.mockReturnValue({ ...baseViewModel(), isChartLoading: true });
    const { container } = renderPage();

    expect(screen.queryByTestId('stacked-bars')).not.toBeInTheDocument();
    const busy = container.querySelector('[aria-busy="true"]');
    expect(busy?.querySelectorAll('[data-chart-bar]')).toHaveLength(24);
  });

  it('surfaces a chart query error with a retry', () => {
    mocks.viewModel.mockReturnValue({
      ...baseViewModel(),
      chartError: new Error('boom'),
      chart: { data: [], series: [] },
    });
    renderPage();

    expect(screen.getByText('Could not load this window.')).toBeInTheDocument();
    expect(screen.queryByTestId('stacked-bars')).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(mocks.refetchChart).toHaveBeenCalled();
  });

  it('keeps the list and offers a retry when the stats failed', () => {
    const refetch = vi.fn();
    const failed = { ...trigger, statsUnavailable: true, statsFailed: true };
    mocks.viewModel.mockReturnValue({
      ...baseViewModel(),
      refetch,
      statsError: true,
      triggers: [failed],
      kpis: { eventsToday: null, activeTriggers: null, busiestToday: null, busiestCount: 0 },
      groupRows: [
        {
          ...groupRow,
          count24h: null,
          triggers: [{ ...groupRow.triggers[0], trigger: failed, count24h: null }],
        },
      ],
    });
    renderPage();

    expect(screen.getByText('nas-cron')).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent('Could not load the stats of the triggers.');
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(refetch).toHaveBeenCalled();
    expect(screen.queryByText('0')).not.toBeInTheDocument();
    expect(screen.getAllByText('—').length).toBeGreaterThanOrEqual(3);
  });

  it('shows no error bar when the stats loaded', () => {
    renderPage();

    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('notes partial stats without an error bar', () => {
    mocks.viewModel.mockReturnValue({ ...baseViewModel(), statsPartial: true });
    renderPage();

    expect(screen.getByRole('status')).toHaveTextContent('over the stats limit');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('renders a sub line under each KPI', () => {
    renderPage();

    expect(screen.getByText('across 2 groups')).toBeInTheDocument();
    expect(screen.getByText('last 60 seconds')).toBeInTheDocument();
    expect(screen.getByText('of 1 trigger')).toBeInTheDocument();
    expect(screen.getByText('9 events in 24h')).toBeInTheDocument();
  });

  it('offers two actions in the empty state', () => {
    mocks.viewModel.mockReturnValue({ ...baseViewModel(), triggers: [], groupRows: [] });
    renderPage();

    expect(screen.getByRole('button', { name: 'New trigger' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Read the docs' })).toBeInTheDocument();
  });

  it('mirrors the content layout in the loading skeleton', () => {
    mocks.viewModel.mockReturnValue({ ...baseViewModel(), isLoading: true });
    const { container } = renderPage();

    const busy = container.querySelector('[aria-busy="true"]') as HTMLElement;
    expect(busy).not.toBeNull();

    // Title bar, KPI grid, chart + stream row, table.
    const sections = Array.from(busy.children) as HTMLElement[];
    expect(sections).toHaveLength(4);
    expect(sections[0].className).toContain('h-[26px]');

    const kpis = Array.from(sections[1].children) as HTMLElement[];
    expect(kpis).toHaveLength(4);
    expect(kpis[0].className).toContain('h-[100px]');

    const chartRow = Array.from(sections[2].children) as HTMLElement[];
    expect(chartRow).toHaveLength(2);
    expect(chartRow[0].querySelectorAll('[data-chart-bar]')).toHaveLength(24);
    expect(chartRow[1].querySelectorAll('.border-t')).toHaveLength(8);

    const tableRows = sections[3].querySelectorAll('[data-table-row]');
    expect(tableRows).toHaveLength(8);
    expect(tableRows[0].children).toHaveLength(6);
  });

  it('navigates to /events from the live stream explorer link', () => {
    render(
      <MemoryRouter initialEntries={['/dashboard']}>
        <Routes>
          <Route path="/dashboard" element={<DashboardPage />} />
          <Route path="/events" element={<div data-testid="events-page" />} />
        </Routes>
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole('button', { name: /Open explorer/ }));

    expect(screen.getByTestId('events-page')).toBeInTheDocument();
  });

  it('renders the wall cards with the 24h count as the big number', () => {
    renderPage();
    fireEvent.click(screen.getByRole('radio', { name: 'Wall' }));

    expect(screen.getByText('4')).toBeInTheDocument();
    expect(screen.getByText('42 total · —')).toBeInTheDocument();
  });

  it('names the trigger in the table fire tooltip', () => {
    renderPage();

    expect(screen.getByTitle('Fire an event for nas-cron')).toBeInTheDocument();
  });

  it('names the trigger in the wall fire tooltip and label', () => {
    renderPage();
    fireEvent.click(screen.getByRole('radio', { name: 'Wall' }));

    const fire = screen.getByRole('button', { name: 'Fire an event for nas-cron' });
    expect(fire).toHaveAttribute('title', 'Fire an event for nas-cron');
  });

  it('exposes the view switch as a labelled radiogroup', () => {
    renderPage();

    expect(screen.getByRole('radiogroup', { name: 'Dashboard view' })).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: 'Overview' })).toHaveAttribute('aria-checked', 'true');
    expect(screen.getByRole('radio', { name: 'Wall' })).toHaveAttribute('aria-checked', 'false');

    fireEvent.click(screen.getByRole('radio', { name: 'Wall' }));

    expect(screen.getByRole('radio', { name: 'Wall' })).toHaveAttribute('aria-checked', 'true');
  });

  it('gives the view switch and the new-group button the same control height', () => {
    renderPage();

    expect(screen.getByRole('radiogroup', { name: 'Dashboard view' }).className).toContain(
      'h-[30px]',
    );
    expect(screen.getByRole('button', { name: 'New group' }).className).toContain('h-[30px]');
  });
});
