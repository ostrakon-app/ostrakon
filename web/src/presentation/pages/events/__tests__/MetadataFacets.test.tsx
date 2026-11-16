import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import { MetadataFacets as MetadataFacetsData } from '@/domain/entities/Event';
import { eventRepository } from '@/infrastructure/repositories';
import '@/shared/i18n';
import { MetadataFacets } from '../MetadataFacets';

vi.mock('@/infrastructure/repositories', () => ({
  eventRepository: {
    getMetadataFacets: vi.fn(),
  },
}));

const facets = (triggerId: string, partial: Partial<MetadataFacetsData>): MetadataFacetsData => ({
  triggerId,
  field: 'source',
  totalEvents: 0,
  present: 0,
  top: [],
  min: null,
  max: null,
  ...partial,
});

const renderFacets = (
  props: Partial<React.ComponentProps<typeof MetadataFacets>> = {},
  onToggleValue = vi.fn(),
) => {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={queryClient}>
      <MetadataFacets
        fields={{ source: 'string', size: 'number' }}
        totalEventsAnalyzed={10}
        source="GET /triggers/t1/metadata"
        triggerIds={['t1']}
        from="now-24h"
        activeFilters={{}}
        isLoading={false}
        onToggleValue={onToggleValue}
        {...props}
      />
    </QueryClientProvider>,
  );
};

describe('MetadataFacets', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('is fed by the facets endpoint, not by loaded events', async () => {
    vi.mocked(eventRepository.getMetadataFacets).mockImplementation(async (triggerId, params) =>
      params.field === 'size'
        ? facets(triggerId, { field: 'size', totalEvents: 1000, present: 1000, min: 2, max: 90 })
        : facets(triggerId, {
            totalEvents: 1000,
            present: 250,
            top: [
              { value: 'cron', count: 200 },
              { value: 'api', count: 50 },
            ],
          }),
    );

    renderFacets();

    expect(await screen.findByText('25%')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /cron/ })).toHaveTextContent('200');
    expect(screen.getByText('min 2 · max 90')).toBeInTheDocument();
    expect(screen.queryByText(/of loaded/)).not.toBeInTheDocument();
    expect(eventRepository.getMetadataFacets).toHaveBeenCalledWith('t1', {
      field: 'source',
      from: 'now-24h',
      filter: undefined,
      limit: 5,
    });
  });

  it('shows a loading state per field until its facets arrive', async () => {
    let resolveSize: (value: MetadataFacetsData) => void = () => {};
    vi.mocked(eventRepository.getMetadataFacets).mockImplementation((triggerId, params) =>
      params.field === 'size'
        ? new Promise((resolve) => {
            resolveSize = resolve;
          })
        : Promise.resolve(facets(triggerId, { totalEvents: 4, present: 2 })),
    );

    renderFacets();

    expect(await screen.findByText('50%')).toBeInTheDocument();
    expect(screen.getByRole('status', { name: 'Loading size' })).toBeInTheDocument();

    resolveSize(facets('t1', { field: 'size', totalEvents: 4, present: 4 }));

    await waitFor(() =>
      expect(screen.queryByRole('status', { name: 'Loading size' })).not.toBeInTheDocument(),
    );
    expect(screen.getByText('100%')).toBeInTheDocument();
  });

  it('sends the active filter and sums the counts over several triggers', async () => {
    vi.mocked(eventRepository.getMetadataFacets).mockImplementation(async (triggerId) =>
      facets(triggerId, {
        totalEvents: 100,
        present: 100,
        top: [{ value: 'cron', count: triggerId === 't1' ? 30 : 12 }],
      }),
    );

    renderFacets({
      fields: { source: 'string' },
      triggerIds: ['t1', 't2'],
      activeFilters: { page: '/home' },
    });

    expect(await screen.findByRole('button', { name: /cron/ })).toHaveTextContent('42');
    expect(screen.getByText('100%')).toBeInTheDocument();
    expect(eventRepository.getMetadataFacets).toHaveBeenCalledWith(
      't2',
      expect.objectContaining({ filter: '{"page":"/home"}', limit: 20 }),
    );
  });

  it('reports a field whose facets all fail', async () => {
    vi.mocked(eventRepository.getMetadataFacets).mockRejectedValue(new Error('boom'));

    renderFacets({ fields: { source: 'string' } });

    expect(await screen.findByText('Could not load the values.')).toBeInTheDocument();
  });

  it('forwards a facet click', async () => {
    vi.mocked(eventRepository.getMetadataFacets).mockResolvedValue(
      facets('t1', { totalEvents: 1, present: 1, top: [{ value: 'cron', count: 1 }] }),
    );
    const onToggleValue = vi.fn();

    renderFacets({ fields: { source: 'string' } }, onToggleValue);

    fireEvent.click(await screen.findByRole('button', { name: /cron/ }));

    expect(onToggleValue).toHaveBeenCalledWith('source', 'cron');
  });
});
