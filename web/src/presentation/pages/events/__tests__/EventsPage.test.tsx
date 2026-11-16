import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import React from 'react';
import { MemoryRouter, useLocation, useNavigate } from 'react-router-dom';
import { TriggerEvent } from '@/domain/entities/Event';
import { TriggerWithStats } from '@/domain/entities/Trigger';
import { useWorkspaceStore } from '@/presentation/stores/workspaceStore';
import '@/shared/i18n';
import { EventsPage } from '../EventsPage';
import { useEventsExplorer } from '../useEventsExplorer';
import { useFieldFacets } from '../useFieldFacets';

vi.mock('../useEventsExplorer', () => ({
  useEventsExplorer: vi.fn(),
}));

vi.mock('../useFieldFacets', () => ({
  useFieldFacets: vi.fn(),
}));

const triggersState = vi.hoisted(() => ({ data: [] as unknown[], isLoading: false }));

vi.mock('@/presentation/hooks/useTriggers', () => ({
  useTriggersUnscoped: () => ({
    data: triggersState.data,
    isLoading: triggersState.isLoading,
    error: null,
    refetch: vi.fn(),
  }),
}));

const facetsResult = (
  facets: { totalEvents: number; present: number; top?: Array<{ value: string; count: number }> },
  state: { isLoading?: boolean; isError?: boolean } = {},
) => ({
  facets: {
    totalEvents: facets.totalEvents,
    present: facets.present,
    top: (facets.top ?? []).map((facet) => ({ ...facet, label: String(facet.value) })),
    min: null,
    max: null,
  },
  isLoading: state.isLoading ?? false,
  isError: state.isError ?? false,
  isPartial: false,
});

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
  events: [event],
  schema: { fields: { source: 'string' as const }, totalEventsAnalyzed: 10 },
  nextCursor: null,
  isLoadingEvents: false,
  isFetchingNextPage: false,
  isPlaceholderData: false,
  hasMore: false,
  loadMore: vi.fn(),
  eventsError: null,
  refetchEvents: vi.fn(),
  skippedTriggerIds: [],
  truncated: false,
  isLoadingSchema: false,
};

const renderPage = (entry = '/events') =>
  render(
    <MemoryRouter initialEntries={[entry]}>
      <EventsPage />
    </MemoryRouter>,
  );

const lastScope = () => vi.mocked(useEventsExplorer).mock.calls.at(-1)?.[0];
const lastParams = () => vi.mocked(useEventsExplorer).mock.calls.at(-1)?.[1];

const GoTo: React.FC<{ to: string }> = ({ to }) => {
  const navigate = useNavigate();
  return (
    <button type="button" onClick={() => navigate(to)}>
      {to}
    </button>
  );
};

const LocationProbe: React.FC = () => {
  const location = useLocation();
  return <output data-testid="location">{location.search}</output>;
};

describe('EventsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    triggersState.data = [trigger];
    triggersState.isLoading = false;
    useWorkspaceStore.setState({ activeWorkspaceId: 'all', chosen: false });
    vi.mocked(useEventsExplorer).mockReturnValue(mockResult);
    vi.mocked(useFieldFacets).mockReturnValue(
      facetsResult({ totalEvents: 10, present: 10, top: [{ value: 'cron', count: 7 }] }),
    );
  });

  it('renders the page title and toggles a row between collapsed and full JSON', () => {
    renderPage();

    expect(screen.getByRole('heading', { name: 'Events' })).toBeInTheDocument();
    expect(screen.getByText('Metadata schema')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /source/ })).toBeInTheDocument();

    fireEvent.click(screen.getByText('First'));
    expect(screen.getByText(/"trigger_name": "First"/)).toBeInTheDocument();

    fireEvent.click(screen.getByText('First'));
    expect(screen.queryByText(/"trigger_name": "First"/)).not.toBeInTheDocument();
  });

  it('keeps the page title when the account has no triggers', () => {
    triggersState.data = [];
    vi.mocked(useEventsExplorer).mockReturnValue({ ...mockResult, events: [] });

    renderPage();

    expect(screen.getByRole('heading', { name: 'Events' })).toBeInTheDocument();
    expect(screen.getByText('No triggers yet')).toBeInTheDocument();
  });

  it('reports an invalid JSON filter instead of applying it', () => {
    renderPage();

    const input = screen.getByLabelText('filter');
    fireEvent.change(input, { target: { value: '{not json' } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));

    expect(screen.getByText('Filter must be a valid JSON object.')).toBeInTheDocument();
    expect(input).toHaveAttribute('aria-invalid', 'true');
    expect(lastParams()?.filter).toEqual({});
  });

  it('turns a facet click into a filter chip inside the header', () => {
    renderPage();

    fireEvent.click(screen.getByRole('button', { name: /cron/ }));

    const header = screen.getByRole('heading', { name: 'Events' }).closest('header');
    expect(header).not.toBeNull();
    expect(within(header as HTMLElement).getByText('source = cron')).toBeInTheDocument();
    expect(lastParams()?.filter).toEqual({ source: 'cron' });

    fireEvent.click(screen.getByRole('button', { name: 'Remove filter source = cron' }));

    expect(screen.queryByText('source = cron')).not.toBeInTheDocument();
    expect(lastParams()?.filter).toEqual({});
  });

  it('shows a partial-error banner when some triggers fail', () => {
    vi.mocked(useEventsExplorer).mockReturnValue({
      ...mockResult,
      skippedTriggerIds: ['t1'],
    });

    renderPage();

    expect(
      screen.getByText('1 trigger could not be loaded; its events are missing.'),
    ).toBeInTheDocument();
  });

  it('shows a discreet notice when the scope is truncated', () => {
    vi.mocked(useEventsExplorer).mockReturnValue({ ...mockResult, truncated: true });

    renderPage();

    expect(
      screen.getByText(
        'Only the oldest triggers of this scope are shown: the scope exceeds the server limit.',
      ),
    ).toBeInTheDocument();
  });

  it('shows neither banner nor notice for a complete scope', () => {
    renderPage();

    expect(screen.queryByText(/could not be loaded/)).not.toBeInTheDocument();
    expect(screen.queryByText(/exceeds the server limit/)).not.toBeInTheDocument();
  });

  it('renders jsonb object, array and null schema types', () => {
    vi.mocked(useEventsExplorer).mockReturnValue({
      ...mockResult,
      schema: {
        fields: { payload: 'object', tags: 'array', missing: 'null' },
        totalEventsAnalyzed: 1,
      },
    });

    renderPage();

    expect(screen.getByText('object')).toBeInTheDocument();
    expect(screen.getByText('array')).toBeInTheDocument();
    expect(screen.getByText('null')).toBeInTheDocument();
  });

  it('does not render the removed stats panel or trigger scope select', () => {
    renderPage();

    expect(screen.queryByText('Events in range')).not.toBeInTheDocument();
    expect(screen.queryByLabelText('Trigger')).not.toBeInTheDocument();
  });

  it('prints the request scope line and the schema source', () => {
    renderPage();

    expect(screen.getByText('scope: All triggers · range: 24h · filter: —')).toBeInTheDocument();
    expect(screen.getByText('GET /triggers/t1/metadata')).toBeInTheDocument();
  });

  it('shows the server-side coverage of the field', () => {
    vi.mocked(useFieldFacets).mockReturnValue(facetsResult({ totalEvents: 4, present: 2 }));

    renderPage();

    expect(screen.getByText('50%')).toBeInTheDocument();
    expect(screen.getByTitle('present in 50% of events')).toBeInTheDocument();
    expect(screen.queryByText(/of loaded/)).not.toBeInTheDocument();
  });

  it('feeds the facets hook with the scope, range and active filter', () => {
    renderPage('/events?trigger=t1');

    expect(useFieldFacets).toHaveBeenCalledWith(
      expect.objectContaining({
        scope: { triggerIds: ['t1'] },
        field: 'source',
        from: 'now-24h',
      }),
    );

    fireEvent.click(screen.getByRole('button', { name: /cron/ }));

    expect(useFieldFacets).toHaveBeenLastCalledWith(
      expect.objectContaining({ field: 'source', filter: '{"source":"cron"}' }),
    );
  });

  it('shows a loading state per field while its facets load', () => {
    vi.mocked(useFieldFacets).mockReturnValue(
      facetsResult({ totalEvents: 0, present: 0 }, { isLoading: true }),
    );

    renderPage();

    expect(screen.getByRole('status', { name: 'Loading source' })).toBeInTheDocument();
    expect(screen.queryByText('0%')).not.toBeInTheDocument();
  });

  it('shows at most four metadata columns', () => {
    vi.mocked(useEventsExplorer).mockReturnValue({
      ...mockResult,
      schema: {
        fields: { a: 'string', b: 'string', c: 'string', d: 'string', e: 'string' },
        totalEventsAnalyzed: 1,
      },
    });

    renderPage();

    for (const field of ['a', 'b', 'c', 'd']) {
      expect(screen.getByRole('columnheader', { name: field })).toBeInTheDocument();
    }
    expect(screen.queryByRole('columnheader', { name: 'e' })).not.toBeInTheDocument();
  });

  it('renders a single centred row when there are no events', () => {
    vi.mocked(useEventsExplorer).mockReturnValue({ ...mockResult, events: [] });

    renderPage();

    expect(screen.getByText('No events in this range')).toBeInTheDocument();
    expect(
      screen.queryByText('Try widening the time range or clearing filters.'),
    ).not.toBeInTheDocument();
  });

  it('reads the trigger scope from the URL and clears it from the chip', () => {
    render(
      <MemoryRouter initialEntries={['/events?trigger=t1']}>
        <EventsPage />
        <LocationProbe />
      </MemoryRouter>,
    );

    expect(lastScope()).toEqual({ triggerIds: ['t1'] });
    expect(screen.getByText('trigger = First')).toBeInTheDocument();
    expect(screen.getByTestId('location').textContent).toBe('?trigger=t1');

    fireEvent.click(screen.getByRole('button', { name: 'Remove filter trigger = First' }));

    expect(lastScope()).toEqual({ scope: 'all' });
    expect(screen.queryByText('trigger = First')).not.toBeInTheDocument();
    expect(screen.getByTestId('location').textContent).toBe('');
  });

  it('follows a new trigger scope when the URL changes in place', () => {
    render(
      <MemoryRouter initialEntries={['/events']}>
        <EventsPage />
        <GoTo to="/events?trigger=t1" />
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole('button', { name: '/events?trigger=t1' }));

    expect(lastScope()).toEqual({ triggerIds: ['t1'] });
  });

  it('explores the active workspace: All is scope=all, never owner=all', () => {
    useWorkspaceStore.setState({ activeWorkspaceId: 'all' });
    renderPage();

    expect(lastScope()).toEqual({ scope: 'all' });
  });

  it('explores the Personal workspace as owner=personal', () => {
    useWorkspaceStore.setState({ activeWorkspaceId: 'personal' });
    renderPage();

    expect(lastScope()).toEqual({ owner: 'personal' });
  });

  it('explores an organization workspace as owner=tenant:<id>', () => {
    useWorkspaceStore.setState({ activeWorkspaceId: 'org-1' });
    renderPage();

    expect(lastScope()).toEqual({ owner: 'tenant:org-1' });
  });

  it('lets a ?trigger= selection win over the workspace', () => {
    useWorkspaceStore.setState({ activeWorkspaceId: 'org-1' });
    renderPage('/events?trigger=t1');

    expect(lastScope()).toEqual({ triggerIds: ['t1'] });
  });

  it('follows a workspace switch', () => {
    useWorkspaceStore.setState({ activeWorkspaceId: 'personal' });
    renderPage();
    expect(lastScope()).toEqual({ owner: 'personal' });

    act(() => useWorkspaceStore.setState({ activeWorkspaceId: 'org-1' }));

    expect(lastScope()).toEqual({ owner: 'tenant:org-1' });
  });

  it('reads the whole overview as scope=all when no trigger is selected', () => {
    renderPage();

    expect(lastScope()).toEqual({ scope: 'all' });
  });

  it('explains an unknown trigger scope and lets the user clear it', () => {
    vi.mocked(useEventsExplorer).mockReturnValue({ ...mockResult, events: [] });

    renderPage('/events?trigger=ghost');

    // Unknown trigger: the explorer queries are disabled.
    expect(lastScope()).toBeNull();
    expect(screen.getByRole('alert')).toHaveTextContent('Unknown trigger scope: ghost');
    expect(screen.queryByRole('table')).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Clear scope' }));

    expect(lastScope()).toEqual({ scope: 'all' });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('counts a null value as present for coverage while the facet panel has nothing to show', () => {
    vi.mocked(useFieldFacets).mockReturnValue(facetsResult({ totalEvents: 2, present: 1 }));
    vi.mocked(useEventsExplorer).mockReturnValue({
      ...mockResult,
      schema: { fields: { payload: 'object' }, totalEventsAnalyzed: 2 },
    });

    renderPage();

    expect(screen.getByText('50%')).toBeInTheDocument();
    // The field is open by default (first four are), and the null value is not
    // a returned facet, so the panel has nothing to list.
    expect(screen.getByText('Not present in these events.')).toBeInTheDocument();
  });
});

describe('EventsPage server-side CSV export', () => {
  const exportCsv = vi.fn();

  beforeEach(async () => {
    vi.clearAllMocks();
    triggersState.data = [trigger];
    vi.mocked(useEventsExplorer).mockReturnValue(mockResult);
    vi.mocked(useFieldFacets).mockReturnValue(
      facetsResult({ totalEvents: 10, present: 10, top: [{ value: 'cron', count: 7 }] }),
    );
    const { eventRepository } = await import('@/infrastructure/repositories');
    vi.spyOn(eventRepository, 'exportEventsCsv').mockImplementation(exportCsv);
    URL.createObjectURL = vi.fn(() => 'blob:x');
    URL.revokeObjectURL = vi.fn();
  });

  it('downloads the server CSV for the scoped trigger with the current range and filters', async () => {
    exportCsv.mockResolvedValue({ blob: new Blob(['a']), filename: 'first-events.csv' });
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
    renderPage('/events?trigger=t1');

    fireEvent.click(screen.getByRole('button', { name: /export csv/i }));

    await waitFor(() => expect(click).toHaveBeenCalled());
    expect(exportCsv).toHaveBeenCalledWith('t1', { from: 'now-24h', to: 'now', filter: undefined });
    expect(URL.revokeObjectURL).not.toHaveBeenCalled();
    click.mockRestore();
  });

  it('forwards the active filters to the export', async () => {
    exportCsv.mockResolvedValue({ blob: new Blob(['a']), filename: null });
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
    renderPage('/events?trigger=t1');

    fireEvent.click(screen.getByRole('button', { name: /cron/ }));
    fireEvent.click(screen.getByRole('button', { name: /export csv/i }));

    await waitFor(() => expect(exportCsv).toHaveBeenCalled());
    expect(exportCsv).toHaveBeenCalledWith('t1', {
      from: 'now-24h',
      to: 'now',
      filter: JSON.stringify({ source: 'cron' }),
    });
    click.mockRestore();
  });
});

describe('EventsPage export button label', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    triggersState.data = [trigger];
  });

  it('says CSV export for a single trigger and flags loaded events for several', () => {
    vi.mocked(useEventsExplorer).mockReturnValue(mockResult);
    const { unmount } = renderPage();
    expect(screen.getByRole('button', { name: 'Export CSV' })).toBeInTheDocument();
    unmount();

    triggersState.data = [trigger, { ...trigger, id: 't2', name: 'Second' }];
    vi.mocked(useEventsExplorer).mockReturnValue(mockResult);
    renderPage();
    expect(screen.getByRole('button', { name: 'Export CSV (loaded events)' })).toBeInTheDocument();
  });
});
