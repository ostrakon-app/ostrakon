import { Trigger } from '@/domain/entities/Trigger';
import { TriggerRepository } from '@/domain/repositories/TriggerRepository';
import { EventRepository } from '@/domain/repositories/EventRepository';
import { getTriggersUseCase } from '../getTriggersUseCase';

// Mock enrichTriggerWithStats to isolate use case logic
vi.mock('@/domain/models/triggerModel', () => ({
  enrichTriggerWithStats: vi.fn((trigger, buckets) => ({
    ...trigger,
    count: buckets.reduce((acc: number, b: { count: number }) => acc + b.count, 0),
    trend: buckets.map((b: { count: number }) => b.count),
    buckets,
    totalTriggers: buckets.reduce((acc: number, b: { count: number }) => acc + b.count, 0).toString(),
    colorClass: 'text-blue-400',
    bgClass: 'bg-blue-500/20',
    strokeColor: '#60a5fa',
    icon: 'bolt',
  })),
}));

const mockTriggers: Trigger[] = [
  {
    id: 'trigger-1',
    name: 'Trigger A',
    slug: 'trigger-a',
    color: '#3b82f6',
    tags: ['app'],
    accountId: 'account-1',
    createdAt: '2026-01-01T00:00:00Z',
    allowPublicEvents: false,
    eventMode: 'click',
    maxBatchSize: null,
    totalEvents: 100,
    groupId: null,
  },
  {
    id: 'trigger-2',
    name: 'Trigger B',
    slug: 'trigger-b',
    color: '#ef4444',
    description: 'Second trigger',
    tags: ['api'],
    accountId: 'account-1',
    createdAt: '2026-01-02T00:00:00Z',
    allowPublicEvents: true,
    eventMode: 'both',
    maxBatchSize: 50,
    totalEvents: 200,
    groupId: null,
  },
];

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
  getEvents: vi.fn(),
  getMetadataSchema: vi.fn(),
  exportEventsCsv: vi.fn(),
  getGeo: vi.fn(),
  getMetadataFacets: vi.fn(),
  ...overrides,
});

beforeEach(() => {
  vi.clearAllMocks();
});

describe('getTriggersUseCase', () => {
  it('returns all triggers with enriched stats', async () => {
    const buckets = [{ time: '2026-01-01T00:00:00Z', count: 5 }];
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockResolvedValue(mockTriggers),
    });
    const eventRepo = makeEventRepo({
      getStats: vi.fn().mockResolvedValue({ triggerId: '', total: 5, from: '', to: '', buckets }),
    });

    const getTriggers = getTriggersUseCase(triggerRepo, eventRepo);
    const result = await getTriggers({ interval: '1h' });

    expect(result).toHaveLength(2);
    expect(result[0].count).toBe(5);
    expect(result[1].count).toBe(5);
    expect(eventRepo.getStats).toHaveBeenCalledTimes(2);
    expect(triggerRepo.getAll).toHaveBeenCalledWith(undefined, undefined);
  });

  it('skips stats entirely when no stats params are given', async () => {
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockResolvedValue(mockTriggers),
    });
    const eventRepo = makeEventRepo();

    const getTriggers = getTriggersUseCase(triggerRepo, eventRepo);
    const result = await getTriggers();

    expect(result).toHaveLength(2);
    expect(result[0].count).toBe(0);
    expect(result[0].buckets).toEqual([]);
    expect(eventRepo.getStats).not.toHaveBeenCalled();
  });

  it('passes statsParams to event repository', async () => {
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockResolvedValue([mockTriggers[0]]),
    });
    const eventRepo = makeEventRepo({
      getStats: vi.fn().mockResolvedValue({ triggerId: '', total: 0, from: '', to: '', buckets: [] }),
    });

    const getTriggers = getTriggersUseCase(triggerRepo, eventRepo);
    await getTriggers({ from: 'now-24h', interval: '1h' });

    expect(eventRepo.getStats).toHaveBeenCalledWith('trigger-1', { from: 'now-24h', interval: '1h' });
  });

  it('passes tags filter to repository', async () => {
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockResolvedValue([mockTriggers[0]]),
    });
    const eventRepo = makeEventRepo({
      getStats: vi.fn().mockResolvedValue({ triggerId: '', total: 0, from: '', to: '', buckets: [] }),
    });

    const getTriggers = getTriggersUseCase(triggerRepo, eventRepo);
    await getTriggers({ interval: '1h' }, 'app,api');

    expect(triggerRepo.getAll).toHaveBeenCalledWith('app,api', undefined);
  });

  it('passes the owner filter to the repository', async () => {
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockResolvedValue([mockTriggers[0]]),
    });
    const eventRepo = makeEventRepo({
      getStats: vi.fn().mockResolvedValue({ triggerId: '', total: 0, from: '', to: '', buckets: [] }),
    });

    const getTriggers = getTriggersUseCase(triggerRepo, eventRepo);
    await getTriggers({ interval: '1h' }, undefined, 'tenant:acme');

    expect(triggerRepo.getAll).toHaveBeenCalledWith(undefined, 'tenant:acme');
  });

  it('returns triggers with empty stats when event repository fails for one', async () => {
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockResolvedValue(mockTriggers),
    });
    const eventRepo = makeEventRepo({
      getStats: vi.fn()
        .mockResolvedValueOnce({ triggerId: 'trigger-1', total: 3, from: '', to: '', buckets: [{ time: '', count: 3 }] })
        .mockRejectedValueOnce(new Error('Stats unavailable')),
    });

    const consoleSpy = vi.spyOn(console, 'warn').mockImplementation(() => {});
    const getTriggers = getTriggersUseCase(triggerRepo, eventRepo);
    const result = await getTriggers({ interval: '1h' });

    expect(result).toHaveLength(2);
    expect(result[0].count).toBe(3);
    expect(result[1].count).toBe(0);
    expect(result[1].buckets).toEqual([]);
    expect(consoleSpy).toHaveBeenCalledWith('Failed to fetch stats for trigger trigger-2');
    consoleSpy.mockRestore();
  });

  it('propagates error when trigger repository fails', async () => {
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockRejectedValue(new Error('Network error')),
    });
    const eventRepo = makeEventRepo();

    const getTriggers = getTriggersUseCase(triggerRepo, eventRepo);
    await expect(getTriggers()).rejects.toThrow('Network error');

    expect(eventRepo.getStats).not.toHaveBeenCalled();
  });

  it('returns empty array when no triggers exist', async () => {
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockResolvedValue([]),
    });
    const eventRepo = makeEventRepo();

    const getTriggers = getTriggersUseCase(triggerRepo, eventRepo);
    const result = await getTriggers();

    expect(result).toEqual([]);
    expect(eventRepo.getStats).not.toHaveBeenCalled();
  });
});
