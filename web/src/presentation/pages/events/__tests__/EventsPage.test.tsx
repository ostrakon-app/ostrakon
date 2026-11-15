import { fireEvent, render, screen, within } from '@testing-library/react';
import React from 'react';
import { TriggerEvent } from '@/domain/entities/Event';
import { TriggerWithStats } from '@/domain/entities/Trigger';
import '@/shared/i18n';
import { EventsPage } from '../EventsPage';
import { useEventsExplorer } from '../useEventsExplorer';

vi.mock('react-router-dom', () => ({
  useNavigate: () => vi.fn(),
}));

vi.mock('../useEventsExplorer', () => ({
  useEventsExplorer: vi.fn(),
}));

const trigger: TriggerWithStats = {
  id: 't1',
  name: 'First',
  slug: 'first',
  color: null,
  tags: [],
  accountId: 'account-1',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'both',
  maxBatchSize: null,
  totalEvents: 1,
  groupId: null,
  count: 1,
  trend: [],
  buckets: [],
  totalTriggers: '1',
  colorClass: '',
  bgClass: '',
  strokeColor: '',
  icon: 'bolt',
};

const event: TriggerEvent = {
  time: '2026-01-01T10:00:00Z',
  triggerId: 't1',
  metadata: { source: 'cron' },
};

const mockResult = {
  triggers: [trigger],
  scopedTriggers: [trigger],
  isLoadingTriggers: false,
  triggersError: null,
  refetchTriggers: vi.fn(),
  events: [event],
  schema: { fields: { source: 'string' as const }, totalEventsAnalyzed: 10 },
  stats: { total: 0, buckets: [] },
  nextCursor: null,
  isLoadingEvents: false,
  isFetchingNextPage: false,
  isPlaceholderData: false,
  hasMore: false,
  loadMore: vi.fn(),
  eventsError: null,
  refetchEvents: vi.fn(),
  failedTriggerIds: [],
  isLoadingSchema: false,
  isLoadingStats: false,
};

describe('EventsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(useEventsExplorer).mockReturnValue(mockResult);
  });

  it('renders the schema sidebar and expands a row to its full JSON', () => {
    render(<EventsPage />);

    expect(screen.getByRole('heading', { name: 'Events' })).toBeInTheDocument();
    expect(screen.getByText('Metadata schema')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /source/ })).toBeInTheDocument();

    const table = screen.getByRole('table');
    const row = within(table).getByText('First').closest('tr');
    expect(row).not.toBeNull();
    fireEvent.click(row as HTMLTableRowElement);

    expect(screen.getByText(/"trigger_name": "First"/)).toBeInTheDocument();
  });

  it('shows an empty state when the account has no triggers', () => {
    vi.mocked(useEventsExplorer).mockReturnValue({
      ...mockResult,
      triggers: [],
      scopedTriggers: [],
      events: [],
    });

    render(<EventsPage />);

    expect(screen.getByText('No triggers yet')).toBeInTheDocument();
  });

  it('reports an invalid JSON filter instead of applying it', () => {
    render(<EventsPage />);

    const input = screen.getByLabelText('filter');
    fireEvent.change(input, { target: { value: '{not json' } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));

    expect(screen.getByText('Filter must be a valid JSON object.')).toBeInTheDocument();
    expect(input).toHaveAttribute('aria-invalid', 'true');
    expect(vi.mocked(useEventsExplorer).mock.calls.at(-1)?.[0].filter).toEqual({});
  });

  it('turns a facet click into a filter chip', () => {
    render(<EventsPage />);

    fireEvent.click(screen.getByRole('button', { name: /cron/ }));

    expect(screen.getByText('source = cron')).toBeInTheDocument();
    expect(vi.mocked(useEventsExplorer).mock.calls.at(-1)?.[0].filter).toEqual({
      source: 'cron',
    });

    fireEvent.click(screen.getByRole('button', { name: 'Remove filter source = cron' }));

    expect(screen.queryByText('source = cron')).not.toBeInTheDocument();
    expect(vi.mocked(useEventsExplorer).mock.calls.at(-1)?.[0].filter).toEqual({});
  });

  it('shows a partial-error banner when some triggers fail', () => {
    vi.mocked(useEventsExplorer).mockReturnValue({
      ...mockResult,
      failedTriggerIds: ['t1'],
    });

    render(<EventsPage />);

    expect(
      screen.getByText('1 trigger could not be loaded; its events are missing.'),
    ).toBeInTheDocument();
  });

  it('renders jsonb object, array and null schema types', () => {
    vi.mocked(useEventsExplorer).mockReturnValue({
      ...mockResult,
      schema: {
        fields: { payload: 'object', tags: 'array', missing: 'null' },
        totalEventsAnalyzed: 1,
      },
    });

    render(<EventsPage />);

    expect(screen.getByText('object')).toBeInTheDocument();
    expect(screen.getByText('array')).toBeInTheDocument();
    expect(screen.getByText('null')).toBeInTheDocument();
  });
});
