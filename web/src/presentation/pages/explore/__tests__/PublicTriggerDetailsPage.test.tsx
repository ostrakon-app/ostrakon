import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import '@/shared/i18n';
import type { TriggerEventsResponse } from '@/domain/entities/Event';
import type { StatsResponse } from '@/domain/entities/Stats';
import type { PublicTrigger } from '@/domain/entities/Trigger';
import { PublicTriggerDetailsPage } from '../PublicTriggerDetailsPage';
import { summarizeEventMetadata } from '../publicTriggerMetadata';

const mocks = vi.hoisted(() => ({
  usePublicTrigger: vi.fn(),
  usePublicTriggerStats: vi.fn(),
  usePublicTriggerEvents: vi.fn(),
  usePublicTriggerPanes: vi.fn(),
  mutateAsync: vi.fn(),
}));

vi.mock('@/presentation/hooks/usePublicTriggers', () => ({
  usePublicTrigger: mocks.usePublicTrigger,
  usePublicTriggerStats: mocks.usePublicTriggerStats,
  usePublicTriggerEvents: mocks.usePublicTriggerEvents,
  usePublicTriggerPanes: mocks.usePublicTriggerPanes,
  useCreatePublicEvent: () => ({ mutateAsync: mocks.mutateAsync, isPending: false }),
}));

vi.mock('@/presentation/hooks/useSSE', () => ({
  useSSEPublicTriggerEvents: () => ({ connectionState: 'disconnected', lastHeartbeat: null }),
}));

vi.mock('@/presentation/components/ui/charts', () => ({
  Bars: () => <div data-testid="bar-chart" />,
  LineChart: () => <div data-testid="line-chart" />,
  AreaChart: () => <div data-testid="area-chart" />,
}));

vi.mock('@/presentation/components/features/PaneChart', () => ({
  PaneChart: ({ source }: { source?: { type: string; paneId: string; triggerId: string } }) => (
    <div
      data-testid="pane-chart"
      data-source={source?.type}
      data-pane={source?.paneId}
      data-trigger={source?.triggerId}
    />
  ),
}));

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const trigger: PublicTrigger = {
  id: 'trigger-1',
  name: 'Global Clicker',
  color: '#3b82f6',
  description: 'A global counter anyone can increment.',
  tags: ['analytics'],
  owner: 'Acme Corp',
  ownerType: 'tenant',
  allowPublicEvents: true,
  eventMode: 'both',
  maxBatchSize: null,
  totalEvents: 1234,
};

const stats: StatsResponse = {
  triggerId: 'trigger-1',
  total: 42,
  from: 'now-24h',
  to: '',
  buckets: [
    { time: '2026-01-01T00:00:00Z', count: 10 },
    { time: '2026-01-01T01:00:00Z', count: 32 },
  ],
};

const events: TriggerEventsResponse = {
  triggerId: 'trigger-1',
  events: [
    {
      time: '2026-01-01T00:00:00Z',
      triggerId: 'trigger-1',
      metadata: { host: 'sekai', _source_ip: '10.0.0.1' },
    },
  ],
  nextCursor: null,
  hasMore: false,
};

const renderPage = () =>
  render(
    <MemoryRouter initialEntries={['/explore/trigger-1']}>
      <Routes>
        <Route path="/explore/:id" element={<PublicTriggerDetailsPage />} />
      </Routes>
    </MemoryRouter>
  );

// Local noon, so the date inputs, read as local dates, mean the same day in every timezone.
const NOW = new Date(2026, 5, 15, 12);

const day = (daysAgo: number) => {
  const date = new Date();
  date.setDate(date.getDate() - daysAgo);
  const pad = (value: number) => String(value).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
};

// Only Date is faked, timers stay real.
beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});

afterEach(() => {
  vi.useRealTimers();
});

const setDefaults = () => {
  vi.clearAllMocks();
  mocks.usePublicTrigger.mockReturnValue({
    data: trigger,
    isLoading: false,
    isError: false,
    refetch: vi.fn(),
  });
  mocks.usePublicTriggerStats.mockReturnValue({ data: stats, isLoading: false });
  mocks.usePublicTriggerEvents.mockReturnValue({ data: events });
  mocks.usePublicTriggerPanes.mockReturnValue({ data: [], error: null, isError: false });
};

describe('PublicTriggerDetailsPage', () => {
  beforeEach(setDefaults);

  it('renders the public hero, badges, KPIs and recent events', () => {
    renderPage();

    expect(screen.getByRole('heading', { name: 'Global Clicker' })).toBeInTheDocument();
    expect(screen.getByText('Public')).toBeInTheDocument();
    expect(screen.getByText('Open')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /fire event/i })).toBeInTheDocument();
    expect(screen.getByText('Recent events')).toBeInTheDocument();
    expect(screen.getByText('System metadata is hidden')).toBeInTheDocument();
    expect(screen.getByText('host=sekai')).toBeInTheDocument();
    expect(screen.queryByText(/10\.0\.0\.1/)).not.toBeInTheDocument();
    expect(screen.getByText('No API key needed for public triggers.')).toBeInTheDocument();
  });

  it('shows the owner beside the description and no caption under the total', () => {
    renderPage();

    expect(screen.getByText('by Acme Corp')).toBeInTheDocument();
    expect(screen.getByText((1234).toLocaleString())).toBeInTheDocument();
    expect(screen.queryByText('Total events')).not.toBeInTheDocument();
  });

  it('shows the read-only notice when public events are disabled', () => {
    mocks.usePublicTrigger.mockReturnValue({
      data: { ...trigger, allowPublicEvents: false },
      isLoading: false,
      isError: false,
      refetch: vi.fn(),
    });

    renderPage();

    expect(screen.getByText('Read-only')).toBeInTheDocument();
    expect(screen.getByText('Only the owner can fire events')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /fire event/i })).not.toBeInTheDocument();
  });

  it('shows the error state and retries the trigger query', () => {
    const refetch = vi.fn();
    mocks.usePublicTrigger.mockReturnValue({
      data: undefined,
      isLoading: false,
      isError: true,
      refetch,
    });

    renderPage();

    expect(screen.getByText('Trigger not found')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /retry/i }));
    expect(refetch).toHaveBeenCalledTimes(1);
  });

  it('shows the not-found state when the trigger does not exist', () => {
    mocks.usePublicTrigger.mockReturnValue({
      data: undefined,
      isLoading: false,
      isError: false,
      refetch: vi.fn(),
    });

    renderPage();

    expect(screen.getByText('Trigger not found')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /go back/i })).toBeInTheDocument();
  });

  it('shows a skeleton while the trigger loads', () => {
    mocks.usePublicTrigger.mockReturnValue({
      data: undefined,
      isLoading: true,
      isError: false,
      refetch: vi.fn(),
    });

    renderPage();

    expect(screen.getByTestId('public-trigger-skeleton')).toBeInTheDocument();
  });

  it('offers the interval selector and the three chart types', () => {
    renderPage();

    expect(screen.getByRole('combobox', { name: 'Interval' })).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: 'Bar' })).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: 'Line' })).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: 'Area' })).toBeInTheDocument();
  });

  it('renders the chart primitive for the selected chart type', () => {
    renderPage();

    expect(screen.getByTestId('bar-chart')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('radio', { name: 'Line' }));
    expect(screen.getByTestId('line-chart')).toBeInTheDocument();
    expect(screen.queryByTestId('bar-chart')).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('radio', { name: 'Area' }));
    expect(screen.getByTestId('area-chart')).toBeInTheDocument();
  });
});

describe('summarizeEventMetadata', () => {
  it('drops system metadata keys prefixed with an underscore', () => {
    expect(
      summarizeEventMetadata({
        host: 'sekai',
        status: 'ok',
        _source_ip: '10.0.0.1',
        _user_agent: 'curl',
      })
    ).toBe('host=sekai · status=ok');
  });

  it('returns a dash when only private metadata is present', () => {
    expect(summarizeEventMetadata({ _source_ip: '10.0.0.1' })).toBe('—');
  });
});

describe('PublicTriggerDetailsPage public panes', () => {
  beforeEach(setDefaults);

    const publicPane = (id: string, name: string, width: 'half' | 'full', position: number) => ({
      id,
      name,
      width,
      position,
      config: { viz: 'bars' as const, dimension: 'env', interval: '1h' as const },
    });

    it('shows the public panes read-only, in order, with their width and a public source', () => {
      mocks.usePublicTriggerPanes.mockReturnValue({
        data: [
          publicPane('pane-a', 'By env', 'full', 0),
          publicPane('pane-b', 'By region', 'half', 1),
        ],
        error: null,
        isError: false,
      });

      renderPage();

      const headings = screen
        .getAllByRole('heading', { level: 2 })
        .map((heading) => heading.textContent)
        .filter((text) => text === 'By env' || text === 'By region');
      expect(headings).toEqual(['By env', 'By region']);
      expect(mocks.usePublicTriggerPanes).toHaveBeenCalledWith('trigger-1');

      const cards = screen.getByTestId('public-panes').querySelectorAll('section');
      expect(cards[0]).toHaveAttribute('data-width', 'full');
      expect(cards[0]).toHaveClass('sm:col-span-2');
      expect(cards[1]).toHaveAttribute('data-width', 'half');
      expect(cards[1]).not.toHaveClass('sm:col-span-2');

      const charts = screen.getAllByTestId('pane-chart');
      expect(charts.map((chart) => chart.getAttribute('data-pane'))).toEqual(['pane-a', 'pane-b']);
      charts.forEach((chart) => {
        expect(chart).toHaveAttribute('data-source', 'public');
        expect(chart).toHaveAttribute('data-trigger', 'trigger-1');
      });

      const panes = screen.getByTestId('public-panes');
      expect(panes.querySelector('button')).toBeNull();
      expect(screen.getByText(/at most the last 30 days/i)).toBeInTheDocument();
    });

    it('shows nothing extra when no pane is public', () => {
      renderPage();

      expect(screen.queryByTestId('public-panes')).not.toBeInTheDocument();
      expect(screen.queryByTestId('pane-chart')).not.toBeInTheDocument();
      expect(screen.queryByText(/panes of this trigger/i)).not.toBeInTheDocument();
    });

    it('shows nothing while the panes load', () => {
      mocks.usePublicTriggerPanes.mockReturnValue({ data: undefined, error: null, isError: false });

      renderPage();

      expect(screen.queryByTestId('public-panes')).not.toBeInTheDocument();
      expect(screen.getByRole('heading', { name: 'Global Clicker' })).toBeInTheDocument();
    });

    it('notes a 429 and keeps the rest of the page', () => {
      mocks.usePublicTriggerPanes.mockReturnValue({
        data: undefined,
        error: Object.assign(new Error('Too many'), { status: 429 }),
        isError: true,
      });

      renderPage();

      expect(screen.getByText(/too many requests/i)).toBeInTheDocument();
      expect(screen.getByText('Recent events')).toBeInTheDocument();
    });

    it('notes any other failure and keeps the rest of the page', () => {
      mocks.usePublicTriggerPanes.mockReturnValue({
        data: undefined,
        error: Object.assign(new Error('boom'), { status: 500 }),
        isError: true,
      });

      renderPage();

      expect(screen.getByText('The panes of this trigger could not be loaded.')).toBeInTheDocument();
      expect(screen.getByRole('heading', { name: 'Global Clicker' })).toBeInTheDocument();
    });
});

describe('PublicTriggerDetailsPage recent events window', () => {
  beforeEach(setDefaults);

  const emptyNote = 'No events in the last 30 days. The list does not go further back.';
  const listNote = 'The list only covers the last 30 days.';

  const emptyList = () =>
    mocks.usePublicTriggerEvents.mockReturnValue({ data: { ...events, events: [] } });

  const openRange = () => fireEvent.click(screen.getByRole('combobox', { name: 'Time range' }));

  const pickPreset = (preset: string) => {
    openRange();
    fireEvent.click(screen.getByRole('option', { name: preset }));
  };

  const pickCustomFrom = (daysAgo: number) => {
    openRange();
    fireEvent.click(screen.getByRole('button', { name: 'Custom' }));
    fireEvent.change(screen.getByLabelText('From'), { target: { value: day(daysAgo) } });
    fireEvent.change(screen.getByLabelText('To'), { target: { value: day(0) } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));
  };

  it.each(['24h', '30d'])('keeps the list texts for %s', (preset) => {
    renderPage();
    pickPreset(preset);

    expect(screen.getByText('host=sekai')).toBeInTheDocument();
    expect(screen.queryByText(listNote)).not.toBeInTheDocument();
  });

  it('keeps the empty text for a short period', () => {
    emptyList();
    renderPage();

    expect(screen.getByText('No recent events yet')).toBeInTheDocument();
    expect(screen.queryByText(emptyNote)).not.toBeInTheDocument();
    expect(screen.queryByText(listNote)).not.toBeInTheDocument();
  });

  it.each(['90d', '6m', '1y'])('says the list stops at 30 days for %s', (preset) => {
    renderPage();
    pickPreset(preset);

    expect(screen.getByText('host=sekai')).toBeInTheDocument();
    expect(screen.getByText(listNote)).toBeInTheDocument();
  });

  it('says it in the empty state of a long preset', () => {
    emptyList();
    renderPage();
    pickPreset('90d');

    expect(screen.getByText(emptyNote)).toBeInTheDocument();
    expect(screen.queryByText('No recent events yet')).not.toBeInTheDocument();
    expect(screen.queryByText(listNote)).not.toBeInTheDocument();
  });

  it('says it for a custom range starting more than 30 days ago', () => {
    renderPage();
    pickCustomFrom(45);

    expect(screen.getByText(listNote)).toBeInTheDocument();
  });

  it('says it in the empty state of a long custom range', () => {
    emptyList();
    renderPage();
    pickCustomFrom(45);

    expect(screen.getByText(emptyNote)).toBeInTheDocument();
  });

  it('keeps the list texts for a recent custom range', () => {
    renderPage();
    pickCustomFrom(10);

    expect(screen.queryByText(listNote)).not.toBeInTheDocument();
    expect(screen.getByText('host=sekai')).toBeInTheDocument();
  });
});

describe('PublicTriggerDetailsPage recent events range', () => {
  beforeEach(setDefaults);

  const inRangeNote = 'No events in this range';
  const overlapNote =
    'No events in this range over the last 30 days. The list does not go further back.';
  const tooOldNote = 'The list only goes back 30 days, so it cannot show this range.';
  const last30Note = 'No events in the last 30 days. The list does not go further back.';

  const pickCustom = (fromDaysAgo: number, toDaysAgo: number) => {
    fireEvent.click(screen.getByRole('combobox', { name: 'Time range' }));
    fireEvent.click(screen.getByRole('button', { name: 'Custom' }));
    fireEvent.change(screen.getByLabelText('From'), { target: { value: day(fromDaysAgo) } });
    fireEvent.change(screen.getByLabelText('To'), { target: { value: day(toDaysAgo) } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));
  };

  const listResult = (result: Record<string, unknown>) =>
    mocks.usePublicTriggerEvents.mockReturnValue(result);
  const emptyList = () => listResult({ data: { ...events, events: [] } });
  const listParams = () => mocks.usePublicTriggerEvents.mock.lastCall?.[1];
  const statsParams = () => mocks.usePublicTriggerStats.mock.lastCall?.[1];

  it('sends the end of a custom range to the list, the same as to the chart', () => {
    renderPage();
    pickCustom(20, 10);

    const end = new Date(`${day(10)}T00:00:00`);
    end.setHours(23, 59, 59, 999);
    expect(listParams().to).toBe(end.toISOString());
    expect(listParams().to).toBe(statsParams().to);
    expect(listParams().from).toBe(statsParams().from);
  });

  it('keeps a relative period open up to now', () => {
    renderPage();
    pickCustom(20, 10);
    fireEvent.click(screen.getByRole('combobox', { name: 'Time range' }));
    fireEvent.click(screen.getByRole('option', { name: '7d' }));

    expect(listParams().from).toBe('now-168h');
    expect(listParams().to).toBeUndefined();
  });

  it('says the list does not go back to a range ended more than 30 days ago', () => {
    emptyList();
    renderPage();
    pickCustom(90, 45);

    expect(screen.getByText(tooOldNote)).toBeInTheDocument();
    expect(screen.queryByText(last30Note)).not.toBeInTheDocument();
  });

  it('speaks of the range when it overlaps the limit and ended in the past', () => {
    emptyList();
    renderPage();
    pickCustom(60, 10);

    expect(screen.getByText(overlapNote)).toBeInTheDocument();
    expect(screen.queryByText(last30Note)).not.toBeInTheDocument();
  });

  it('keeps the 30 day text when the overlapping range reaches today', () => {
    emptyList();
    renderPage();
    pickCustom(60, 0);

    expect(screen.getByText(last30Note)).toBeInTheDocument();
  });

  it('speaks of the range for an empty custom range inside the last 30 days', () => {
    emptyList();
    renderPage();
    pickCustom(20, 10);

    expect(screen.getByText(inRangeNote)).toBeInTheDocument();
    expect(screen.queryByText('No recent events yet')).not.toBeInTheDocument();
  });

  it('shows a loading text, not an empty one, while the list loads', () => {
    listResult({ data: undefined, isError: false });
    renderPage();

    expect(screen.getByRole('status')).toHaveTextContent('Loading events…');
    expect(screen.queryByText('No recent events yet')).not.toBeInTheDocument();
  });

  it('shows an error with a retry, not an empty text, when the list fails', () => {
    const refetch = vi.fn();
    listResult({ data: undefined, isError: true, refetch });
    renderPage();

    expect(screen.getByRole('alert')).toHaveTextContent('Could not load events');
    expect(screen.queryByText('No recent events yet')).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /retry/i }));
    expect(refetch).toHaveBeenCalledTimes(1);
  });

  it('keeps the loaded list when a refresh fails', () => {
    listResult({ data: events, isError: true });
    renderPage();

    expect(screen.getByText('host=sekai')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('shows the empty text once the list has loaded empty', () => {
    emptyList();
    renderPage();

    expect(screen.getByRole('status')).toHaveTextContent('No recent events yet');
    expect(screen.queryByText('Loading events…')).not.toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });
});
