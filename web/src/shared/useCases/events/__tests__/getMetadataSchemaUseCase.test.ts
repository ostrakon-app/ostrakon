import { EventRepository } from '@/domain/repositories/EventRepository';
import { MetadataSchemaResponse } from '@/domain/entities/Event';
import { getMetadataSchemaUseCase } from '../getMetadataSchemaUseCase';

const makeEventRepo = (overrides: Partial<EventRepository> = {}): EventRepository => ({
  create: vi.fn(),
  getStats: vi.fn(),
  getScopedStats: vi.fn(),
  getEvents: vi.fn(),
  getMetadataSchema: vi.fn(),
  exportEventsCsv: vi.fn(),
  getGeo: vi.fn(),
  getMetadataFacets: vi.fn(),
  getScopedEvents: vi.fn(),
  getScopedMetadataSchema: vi.fn(),
  getScopedMetadataFacets: vi.fn(),
  getScopedBreakdown: vi.fn(),
  ...overrides,
});

beforeEach(() => {
  vi.clearAllMocks();
});

describe('getMetadataSchemaUseCase', () => {
  const mockSchemaResponse: MetadataSchemaResponse = {
    triggerId: 'trigger-123',
    fields: {
      source: 'string',
      count: 'number',
      active: 'boolean',
    },
    totalEventsAnalyzed: 500,
  };

  it('calls repository.getMetadataSchema with triggerId and returns schema', async () => {
    const repo = makeEventRepo({
      getMetadataSchema: vi.fn().mockResolvedValue(mockSchemaResponse),
    });
    const getMetadataSchema = getMetadataSchemaUseCase(repo);

    const result = await getMetadataSchema('trigger-123');

    expect(repo.getMetadataSchema).toHaveBeenCalledOnce();
    expect(repo.getMetadataSchema).toHaveBeenCalledWith('trigger-123');
    expect(result).toEqual(mockSchemaResponse);
  });

  it('returns schema with all field types', async () => {
    const repo = makeEventRepo({
      getMetadataSchema: vi.fn().mockResolvedValue(mockSchemaResponse),
    });
    const getMetadataSchema = getMetadataSchemaUseCase(repo);

    const result = await getMetadataSchema('trigger-123');

    expect(result.fields.source).toBe('string');
    expect(result.fields.count).toBe('number');
    expect(result.fields.active).toBe('boolean');
  });

  it('returns schema with empty fields when no events analyzed', async () => {
    const emptyResponse: MetadataSchemaResponse = {
      triggerId: 'trigger-456',
      fields: {},
      totalEventsAnalyzed: 0,
    };
    const repo = makeEventRepo({
      getMetadataSchema: vi.fn().mockResolvedValue(emptyResponse),
    });
    const getMetadataSchema = getMetadataSchemaUseCase(repo);

    const result = await getMetadataSchema('trigger-456');

    expect(result.fields).toEqual({});
    expect(result.totalEventsAnalyzed).toBe(0);
  });

  it('propagates errors from repository.getMetadataSchema', async () => {
    const error = new Error('Unauthorized');
    const repo = makeEventRepo({
      getMetadataSchema: vi.fn().mockRejectedValue(error),
    });
    const getMetadataSchema = getMetadataSchemaUseCase(repo);

    await expect(getMetadataSchema('trigger-123')).rejects.toThrow('Unauthorized');
  });

  it('passes the correct triggerId to the repository', async () => {
    const repo = makeEventRepo({
      getMetadataSchema: vi.fn().mockResolvedValue({
        triggerId: 'specific-id',
        fields: {},
        totalEventsAnalyzed: 0,
      }),
    });
    const getMetadataSchema = getMetadataSchemaUseCase(repo);

    await getMetadataSchema('specific-id');

    expect(repo.getMetadataSchema).toHaveBeenCalledWith('specific-id');
  });
});
