import { TriggerEventsResponse, TriggerEventsParams } from '@/domain/entities/Event';
import { EventRepository } from '@/domain/repositories/EventRepository';
import { getTriggerEventsUseCase } from '../getTriggerEventsUseCase';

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

describe('getTriggerEventsUseCase', () => {
  const mockResponse: TriggerEventsResponse = {
    triggerId: 'trigger-123',
    events: [
      {
        time: '2025-01-15T10:30:00Z',
        triggerId: 'trigger-123',
        metadata: { source: 'web', _source_ip: '10.0.0.1' },
      },
      {
        time: '2025-01-15T11:00:00Z',
        triggerId: 'trigger-123',
        metadata: { source: 'api' },
      },
    ],
    nextCursor: 'cursor-abc',
    hasMore: true,
  };

  it('calls repository.getEvents with triggerId and returns events', async () => {
    const repo = makeEventRepo({
      getEvents: vi.fn().mockResolvedValue(mockResponse),
    });
    const getTriggerEvents = getTriggerEventsUseCase(repo);

    const result = await getTriggerEvents('trigger-123');

    expect(repo.getEvents).toHaveBeenCalledOnce();
    expect(repo.getEvents).toHaveBeenCalledWith('trigger-123', undefined);
    expect(result).toEqual(mockResponse);
    expect(result.events).toHaveLength(2);
  });

  it('passes params to repository.getEvents', async () => {
    const repo = makeEventRepo({
      getEvents: vi.fn().mockResolvedValue(mockResponse),
    });
    const getTriggerEvents = getTriggerEventsUseCase(repo);
    const params: TriggerEventsParams = {
      from: '2025-01-01',
      to: '2025-01-31',
      sort: 'desc',
      limit: 50,
    };

    const result = await getTriggerEvents('trigger-123', params);

    expect(repo.getEvents).toHaveBeenCalledWith('trigger-123', params);
    expect(result).toEqual(mockResponse);
  });

  it('passes cursor-based pagination params', async () => {
    const repo = makeEventRepo({
      getEvents: vi.fn().mockResolvedValue(mockResponse),
    });
    const getTriggerEvents = getTriggerEventsUseCase(repo);
    const params: TriggerEventsParams = {
      cursor: 'cursor-abc',
      limit: 20,
    };

    await getTriggerEvents('trigger-123', params);

    expect(repo.getEvents).toHaveBeenCalledWith('trigger-123', params);
  });

  it('propagates errors from repository.getEvents', async () => {
    const error = new Error('Not found');
    const repo = makeEventRepo({ getEvents: vi.fn().mockRejectedValue(error) });
    const getTriggerEvents = getTriggerEventsUseCase(repo);

    await expect(getTriggerEvents('trigger-123')).rejects.toThrow('Not found');
  });

  it('returns response with empty events and no next page', async () => {
    const emptyResponse: TriggerEventsResponse = {
      triggerId: 'trigger-123',
      events: [],
      nextCursor: null,
      hasMore: false,
    };
    const repo = makeEventRepo({
      getEvents: vi.fn().mockResolvedValue(emptyResponse),
    });
    const getTriggerEvents = getTriggerEventsUseCase(repo);

    const result = await getTriggerEvents('trigger-123');

    expect(result.events).toEqual([]);
    expect(result.nextCursor).toBeNull();
    expect(result.hasMore).toBe(false);
  });
});
