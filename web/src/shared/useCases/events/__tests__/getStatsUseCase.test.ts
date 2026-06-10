import { EventRepository, StatsParams } from '@/domain/repositories/EventRepository';
import { StatsResponse } from '@/domain/entities/Stats';
import { getStatsUseCase } from '../getStatsUseCase';

const makeEventRepo = (overrides: Partial<EventRepository> = {}): EventRepository => ({
  create: vi.fn(),
  getStats: vi.fn(),
  getEvents: vi.fn(),
  getMetadataSchema: vi.fn(),
  ...overrides,
});

beforeEach(() => {
  vi.clearAllMocks();
});

describe('getStatsUseCase', () => {
  const mockStatsResponse: StatsResponse = {
    triggerId: 'trigger-123',
    total: 150,
    from: '2025-01-01T00:00:00Z',
    to: '2025-01-31T23:59:59Z',
    buckets: [
      { time: '2025-01-01T00:00:00Z', count: 50 },
      { time: '2025-01-15T00:00:00Z', count: 100 },
    ],
  };

  it('calls repository.getStats with triggerId and returns stats', async () => {
    const repo = makeEventRepo({
      getStats: vi.fn().mockResolvedValue(mockStatsResponse),
    });
    const getStats = getStatsUseCase(repo);

    const result = await getStats('trigger-123');

    expect(repo.getStats).toHaveBeenCalledOnce();
    expect(repo.getStats).toHaveBeenCalledWith('trigger-123', undefined);
    expect(result).toEqual(mockStatsResponse);
  });

  it('passes params to repository.getStats', async () => {
    const repo = makeEventRepo({
      getStats: vi.fn().mockResolvedValue(mockStatsResponse),
    });
    const getStats = getStatsUseCase(repo);
    const params: StatsParams = {
      from: '2025-01-01',
      to: '2025-01-31',
      interval: '1d',
      filter: 'source:web',
    };

    const result = await getStats('trigger-123', params);

    expect(repo.getStats).toHaveBeenCalledWith('trigger-123', params);
    expect(result).toEqual(mockStatsResponse);
  });

  it('passes partial params to repository.getStats', async () => {
    const repo = makeEventRepo({
      getStats: vi.fn().mockResolvedValue(mockStatsResponse),
    });
    const getStats = getStatsUseCase(repo);
    const params: StatsParams = { interval: '1h' };

    await getStats('trigger-123', params);

    expect(repo.getStats).toHaveBeenCalledWith('trigger-123', params);
  });

  it('propagates errors from repository.getStats', async () => {
    const error = new Error('Server error');
    const repo = makeEventRepo({ getStats: vi.fn().mockRejectedValue(error) });
    const getStats = getStatsUseCase(repo);

    await expect(getStats('trigger-123')).rejects.toThrow('Server error');
  });

  it('returns response with empty buckets', async () => {
    const emptyResponse: StatsResponse = {
      triggerId: 'trigger-123',
      total: 0,
      from: '2025-01-01T00:00:00Z',
      to: '2025-01-31T23:59:59Z',
      buckets: [],
    };
    const repo = makeEventRepo({
      getStats: vi.fn().mockResolvedValue(emptyResponse),
    });
    const getStats = getStatsUseCase(repo);

    const result = await getStats('trigger-123');

    expect(result.buckets).toEqual([]);
    expect(result.total).toBe(0);
  });
});
