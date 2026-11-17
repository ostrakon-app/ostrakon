import { MetadataFacets } from '@/domain/entities/Event';
import { EventRepository } from '@/domain/repositories/EventRepository';
import { getMetadataFacetsUseCase } from '../getMetadataFacetsUseCase';

const facets: MetadataFacets = {
  triggerId: 'trigger-123',
  field: 'country',
  totalEvents: 10,
  present: 8,
  top: [{ value: 'FR', count: 5 }],
  min: null,
  max: null,
};

const makeEventRepo = (overrides: Partial<EventRepository> = {}): EventRepository => ({
  create: vi.fn(),
  getStats: vi.fn(),
  getScopedStats: vi.fn(),
  getEvents: vi.fn(),
  getMetadataSchema: vi.fn(),
  getMetadataFacets: vi.fn(),
  getScopedEvents: vi.fn(),
  getScopedMetadataSchema: vi.fn(),
  getScopedMetadataFacets: vi.fn(),
  getScopedBreakdown: vi.fn(),
  getGeo: vi.fn(),
  exportEventsCsv: vi.fn(),
  ...overrides,
});

describe('getMetadataFacetsUseCase', () => {
  it('calls repository.getMetadataFacets with the trigger and params and returns the facets', async () => {
    const repo = makeEventRepo({ getMetadataFacets: vi.fn().mockResolvedValue(facets) });
    const params = { field: 'country', from: 'now-24h', limit: 5 };

    const result = await getMetadataFacetsUseCase(repo)('trigger-123', params);

    expect(repo.getMetadataFacets).toHaveBeenCalledWith('trigger-123', params);
    expect(result).toEqual(facets);
  });

  it('propagates repository errors', async () => {
    const repo = makeEventRepo({
      getMetadataFacets: vi.fn().mockRejectedValue(new Error('Forbidden')),
    });

    await expect(getMetadataFacetsUseCase(repo)('trigger-123', { field: 'a' })).rejects.toThrow(
      'Forbidden',
    );
  });
});
