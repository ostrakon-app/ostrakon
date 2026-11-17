import { Trigger } from '@/domain/entities/Trigger';
import { TriggerRepository } from '@/domain/repositories/TriggerRepository';
import { EventRepository } from '@/domain/repositories/EventRepository';
import { getTriggerDetailsUseCase } from '../getTriggerDetailsUseCase';

// Mock enrichTriggerWithStats so we test the use case, not the model
vi.mock('@/domain/models/triggerModel', () => ({
  enrichTriggerWithStats: vi.fn((trigger, buckets) => ({
    ...trigger,
    count: buckets.reduce((acc: number, b: { count: number }) => acc + b.count, 0),
    trend: buckets.map((b: { count: number }) => b.count),
    buckets,
    totalTriggers: buckets.reduce((acc: number, b: { count: number }) => acc + b.count, 0).toString(),
    colorClass: 'text-red-400',
    bgClass: 'bg-red-500/20',
    strokeColor: '#f87171',
    icon: 'bolt',
  })),
}));

const mockTrigger: Trigger = {
  id: 'trigger-1',
  name: 'Test Trigger',
  slug: 'test-trigger',
  color: '#ef4444',
  description: 'A trigger',
  tags: ['test'],
  accountId: 'account-1',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'click',
  maxBatchSize: null,
  totalEvents: 42,
  groupId: null,
};

const makeTriggerRepo = (overrides: Partial<TriggerRepository> = {}): TriggerRepository => ({
  getAll: vi.fn(),
  getById: vi.fn(),
  create: vi.fn(),
  update: vi.fn(),
  delete: vi.fn(),
  ...overrides,
});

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

describe('getTriggerDetailsUseCase', () => {
  it('returns trigger with stats enriched', async () => {
    const buckets = [
      { time: '2026-01-01T00:00:00Z', count: 5 },
      { time: '2026-01-01T01:00:00Z', count: 10 },
    ];
    const triggerRepo = makeTriggerRepo({
      getById: vi.fn().mockResolvedValue(mockTrigger),
    });
    const eventRepo = makeEventRepo({
      getStats: vi.fn().mockResolvedValue({ triggerId: 'trigger-1', total: 15, from: '', to: '', buckets }),
    });

    const getDetails = getTriggerDetailsUseCase(triggerRepo, eventRepo);
    const result = await getDetails('trigger-1', { interval: '1h' });

    expect(result.count).toBe(15);
    expect(result.trend).toEqual([5, 10]);
    expect(result.icon).toBe('bolt');
    expect(triggerRepo.getById).toHaveBeenCalledWith('trigger-1');
    expect(eventRepo.getStats).toHaveBeenCalledWith('trigger-1', { interval: '1h' });
  });

  it('returns trigger with empty stats when event repository fails', async () => {
    const triggerRepo = makeTriggerRepo({
      getById: vi.fn().mockResolvedValue(mockTrigger),
    });
    const eventRepo = makeEventRepo({
      getStats: vi.fn().mockRejectedValue(new Error('Stats unavailable')),
    });

    const getDetails = getTriggerDetailsUseCase(triggerRepo, eventRepo);
    const result = await getDetails('trigger-1');

    expect(result.count).toBe(0);
    expect(result.buckets).toEqual([]);
    expect(result.icon).toBe('bolt');
    expect(triggerRepo.getById).toHaveBeenCalledWith('trigger-1');
  });

  it('passes stats params to event repository', async () => {
    const triggerRepo = makeTriggerRepo({
      getById: vi.fn().mockResolvedValue(mockTrigger),
    });
    const eventRepo = makeEventRepo({
      getStats: vi.fn().mockResolvedValue({ triggerId: 'trigger-1', total: 0, from: '', to: '', buckets: [] }),
    });

    const getDetails = getTriggerDetailsUseCase(triggerRepo, eventRepo);
    await getDetails('trigger-1', { interval: '24h', from: '2026-01-01', to: '2026-01-31' });

    expect(eventRepo.getStats).toHaveBeenCalledWith('trigger-1', {
      interval: '24h',
      from: '2026-01-01',
      to: '2026-01-31',
    });
  });

  it('propagates error when trigger is not found', async () => {
    const triggerRepo = makeTriggerRepo({
      getById: vi.fn().mockRejectedValue(new Error('Not found')),
    });
    const eventRepo = makeEventRepo();

    const getDetails = getTriggerDetailsUseCase(triggerRepo, eventRepo);
    await expect(getDetails('nonexistent')).rejects.toThrow('Not found');

    expect(eventRepo.getStats).not.toHaveBeenCalled();
  });

  it('works without optional statsParams', async () => {
    const triggerRepo = makeTriggerRepo({
      getById: vi.fn().mockResolvedValue(mockTrigger),
    });
    const eventRepo = makeEventRepo({
      getStats: vi.fn().mockResolvedValue({ triggerId: 'trigger-1', total: 0, from: '', to: '', buckets: [] }),
    });

    const getDetails = getTriggerDetailsUseCase(triggerRepo, eventRepo);
    const result = await getDetails('trigger-1');

    expect(eventRepo.getStats).toHaveBeenCalledWith('trigger-1', undefined);
    expect(result.icon).toBe('bolt');
  });
});
