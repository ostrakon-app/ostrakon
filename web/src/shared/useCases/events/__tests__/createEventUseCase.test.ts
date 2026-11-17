import { EventRepository } from '@/domain/repositories/EventRepository';
import { createEventUseCase } from '../createEventUseCase';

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

describe('createEventUseCase', () => {
  it('calls repository.create with triggerId and metadata', async () => {
    const repo = makeEventRepo();
    const metadata = { source: 'web', count: 42 };
    const createEvent = createEventUseCase(repo);

    await createEvent('trigger-123', metadata);

    expect(repo.create).toHaveBeenCalledOnce();
    expect(repo.create).toHaveBeenCalledWith('trigger-123', metadata);
  });

  it('calls repository.create without metadata when omitted', async () => {
    const repo = makeEventRepo();
    const createEvent = createEventUseCase(repo);

    await createEvent('trigger-123');

    expect(repo.create).toHaveBeenCalledWith('trigger-123', undefined);
  });

  it('calls repository.create with undefined metadata when explicitly undefined', async () => {
    const repo = makeEventRepo();
    const createEvent = createEventUseCase(repo);

    await createEvent('trigger-123', undefined);

    expect(repo.create).toHaveBeenCalledWith('trigger-123', undefined);
  });

  it('propagates errors from repository.create', async () => {
    const error = new Error('Network failure');
    const repo = makeEventRepo({ create: vi.fn().mockRejectedValue(error) });
    const createEvent = createEventUseCase(repo);

    await expect(createEvent('trigger-123')).rejects.toThrow('Network failure');
  });

  it('returns void on success', async () => {
    const repo = makeEventRepo({ create: vi.fn().mockResolvedValue(undefined) });
    const createEvent = createEventUseCase(repo);

    const result = await createEvent('trigger-123', { key: 'value' });

    expect(result).toBeUndefined();
  });
});
