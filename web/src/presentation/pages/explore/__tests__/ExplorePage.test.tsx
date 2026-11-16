import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { MemoryRouter } from 'react-router-dom';
import '@/shared/i18n';
import type { PublicTriggerWithStats } from '@/domain/entities/Trigger';
import { ExplorePage } from '../ExplorePage';

const mocks = vi.hoisted(() => ({
  usePublicTriggers: vi.fn(),
  mutateAsync: vi.fn(),
}));

vi.mock('@/presentation/hooks/usePublicTriggers', () => ({
  usePublicTriggers: mocks.usePublicTriggers,
  useCreatePublicEvent: () => ({ mutateAsync: mocks.mutateAsync, isPending: false }),
}));

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

class MockIntersectionObserver {
  observe = vi.fn();
  unobserve = vi.fn();
  disconnect = vi.fn();
}

const buildTrigger = (
  overrides: Partial<PublicTriggerWithStats> = {}
): PublicTriggerWithStats => ({
  id: 'open-1',
  name: 'Global Clicker',
  color: '#3b82f6',
  description: 'A global counter anyone can increment.',
  tags: ['analytics', 'public'],
  owner: 'Acme Corp',
  ownerType: 'tenant',
  allowPublicEvents: true,
  eventMode: 'both',
  maxBatchSize: null,
  totalEvents: 1234,
  count: 42,
  trend: [1, 2, 3],
  buckets: [],
  colorClass: 'text-blue-400',
  bgClass: 'bg-blue-500/20',
  strokeColor: '#60a5fa',
  ...overrides,
});

const queryResult = (triggers: PublicTriggerWithStats[], overrides = {}) => ({
  data: {
    pages: [
      { triggers, total: triggers.length, limit: 20, offset: 0, statsError: false, statsTruncated: false },
    ],
  },
  isLoading: false,
  isError: false,
  refetch: vi.fn(),
  isFetchingNextPage: false,
  hasNextPage: false,
  fetchNextPage: vi.fn(),
  ...overrides,
});

const renderPage = () =>
  render(
    <MemoryRouter initialEntries={['/explore']}>
      <ExplorePage />
    </MemoryRouter>
  );

describe('ExplorePage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.stubGlobal('IntersectionObserver', MockIntersectionObserver);
    mocks.usePublicTriggers.mockReturnValue(queryResult([buildTrigger()]));
  });

  it('keeps the cards with a dash and a retry bar when the stats failed', () => {
    const refetch = vi.fn();
    const result = queryResult([buildTrigger({ statsUnavailable: true, count: 0 })], { refetch });
    result.data.pages[0].statsError = true;
    mocks.usePublicTriggers.mockReturnValue(result);
    renderPage();

    expect(screen.getByText('Global Clicker')).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent('Could not load the stats of the triggers.');
    expect(screen.getByLabelText('Stats unavailable for this trigger')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(refetch).toHaveBeenCalled();
  });

  it('notes capped stats without an error bar', () => {
    const result = queryResult([buildTrigger()]);
    result.data.pages[0].statsTruncated = true;
    mocks.usePublicTriggers.mockReturnValue(result);
    renderPage();

    expect(screen.getByRole('status')).toHaveTextContent('over the stats limit');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('renders the page header with the trigger count folded into the subtitle', () => {
    renderPage();

    expect(screen.getByRole('heading', { name: 'Explore' })).toBeInTheDocument();
    expect(screen.getByText(/Public triggers from the community\./)).toBeInTheDocument();
    expect(screen.getByText(/1 trigger$/)).toBeInTheDocument();
    expect(screen.queryByText(/1 triggers/)).not.toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Public Triggers' })).not.toBeInTheDocument();
  });

  it('renders always-visible tag chips and filters on click', () => {
    renderPage();

    const chip = screen.getByRole('button', { name: '#analytics' });
    expect(chip).toHaveAttribute('aria-pressed', 'false');

    fireEvent.click(chip);

    expect(mocks.usePublicTriggers).toHaveBeenLastCalledWith(
      expect.objectContaining({ tags: 'analytics' })
    );
  });

  it('renders the range and sort selects with the design options', () => {
    renderPage();

    const range = screen.getByRole('combobox', { name: 'Time Period' });
    fireEvent.click(range);
    expect(screen.getAllByRole('option').map((option) => option.textContent)).toEqual([
      'Last 24h',
      'Last 7d',
      'Last 30d',
      'All time',
    ]);
    fireEvent.mouseDown(document.body);

    const sort = screen.getByRole('combobox', { name: 'Sort by' });
    fireEvent.click(sort);
    expect(screen.getAllByRole('option').map((option) => option.textContent)).toEqual([
      'Most active',
      'Most events',
      'Newest',
      'Name A–Z',
    ]);
  });

  it('skips the stats call and hides the in-range count for "All time"', () => {
    renderPage();

    fireEvent.click(screen.getByRole('combobox', { name: 'Time Period' }));
    fireEvent.click(screen.getByRole('option', { name: 'All time' }));

    expect(mocks.usePublicTriggers).toHaveBeenLastCalledWith({
      search: undefined,
      tags: undefined,
      allowPublicEvents: undefined,
      skipStats: true,
    });
    expect(screen.getByText('by Acme Corp')).toBeInTheDocument();
    expect(screen.queryByText(/42 · by/)).not.toBeInTheDocument();
  });

  it('shows both card actions for an open trigger and only details for a read-only one', () => {
    mocks.usePublicTriggers.mockReturnValue(
      queryResult([
        buildTrigger(),
        buildTrigger({ id: 'read-only-1', name: 'Private Counter', allowPublicEvents: false }),
      ])
    );

    renderPage();

    expect(screen.getAllByRole('button', { name: /view details/i })).toHaveLength(2);
    expect(screen.getAllByRole('button', { name: /fire event/i })).toHaveLength(1);
    expect(screen.getByText('Read-only')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: /fire event/i }));
    expect(mocks.mutateAsync).toHaveBeenCalledWith({ triggerId: 'open-1' });
  });

  it('renders the error state and retries instead of an empty catalogue', () => {
    const refetch = vi.fn();
    mocks.usePublicTriggers.mockReturnValue(
      queryResult([], { data: undefined, isError: true, refetch })
    );

    renderPage();

    expect(screen.getByText('Could not load public triggers')).toBeInTheDocument();
    expect(screen.queryByText('No public triggers found')).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: /retry/i }));
    expect(refetch).toHaveBeenCalledTimes(1);
  });

  it('clears every filter back to the default query', () => {
    mocks.usePublicTriggers.mockReturnValue(queryResult([]));

    renderPage();

    fireEvent.change(screen.getByPlaceholderText('Search public triggers...'), {
      target: { value: 'clicker' },
    });
    fireEvent.click(screen.getByRole('combobox', { name: 'Time Period' }));
    fireEvent.click(screen.getByRole('option', { name: 'All time' }));
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));

    expect(mocks.usePublicTriggers).toHaveBeenLastCalledWith({
      search: undefined,
      tags: undefined,
      allowPublicEvents: undefined,
      timeRange: '24h',
    });
    expect(screen.getByPlaceholderText('Search public triggers...')).toHaveValue('');
  });
});
