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

const scoped = (triggers: Record<string, { time: string; count: number }[]>, skipped: string[] = []) => ({
  triggers,
  skippedTriggerIds: skipped,
  truncated: false,
});

describe('getTriggersUseCase', () => {
  it('returns all triggers with their buckets from ONE scoped stats call', async () => {
    const buckets = [{ time: '2026-01-01T00:00:00Z', count: 5 }];
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockResolvedValue(mockTriggers),
    });
    const eventRepo = makeEventRepo({
      getScopedStats: vi.fn().mockResolvedValue(scoped({ 'trigger-1': buckets, 'trigger-2': [] })),
    });

    const getTriggers = getTriggersUseCase(triggerRepo, eventRepo);
    const result = await getTriggers({ interval: '1h' });

    expect(result).toHaveLength(2);
    expect(result[0].count).toBe(5);
    expect(result[1].count).toBe(0);
    expect(eventRepo.getScopedStats).toHaveBeenCalledTimes(1);
    expect(eventRepo.getStats).not.toHaveBeenCalled();
    expect(triggerRepo.getAll).toHaveBeenCalledWith(undefined, undefined);
  });

  it('asks for 30 triggers with a single stats request', async () => {
    const many = Array.from({ length: 30 }, (_, i) => ({ ...mockTriggers[0], id: `trigger-${i}` }));
    const triggerRepo = makeTriggerRepo({ getAll: vi.fn().mockResolvedValue(many) });
    const eventRepo = makeEventRepo({
      getScopedStats: vi.fn().mockResolvedValue(
        scoped(Object.fromEntries(many.map((trigger) => [trigger.id, []]))),
      ),
    });

    const result = await getTriggersUseCase(triggerRepo, eventRepo)({ interval: '1h' });

    expect(result).toHaveLength(30);
    expect(eventRepo.getScopedStats).toHaveBeenCalledTimes(1);
    expect(eventRepo.getStats).not.toHaveBeenCalled();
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
    expect(eventRepo.getScopedStats).not.toHaveBeenCalled();
  });

  it('passes the stats params and the all-workspaces scope when no owner is given', async () => {
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockResolvedValue([mockTriggers[0]]),
    });
    const eventRepo = makeEventRepo({
      getScopedStats: vi.fn().mockResolvedValue(scoped({ 'trigger-1': [] })),
    });

    const getTriggers = getTriggersUseCase(triggerRepo, eventRepo);
    await getTriggers({ from: 'now-24h', interval: '1h' });

    expect(eventRepo.getScopedStats).toHaveBeenCalledWith(
      { scope: 'all' },
      { from: 'now-24h', interval: '1h' }
    );
  });

  it('passes tags filter to repository', async () => {
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockResolvedValue([mockTriggers[0]]),
    });
    const eventRepo = makeEventRepo({
      getScopedStats: vi.fn().mockResolvedValue(scoped({ 'trigger-1': [] })),
    });

    const getTriggers = getTriggersUseCase(triggerRepo, eventRepo);
    await getTriggers({ interval: '1h' }, 'app,api');

    expect(triggerRepo.getAll).toHaveBeenCalledWith('app,api', undefined);
  });

  it('scopes the stats call to the owner filter of the list', async () => {
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockResolvedValue([mockTriggers[0]]),
    });
    const eventRepo = makeEventRepo({
      getScopedStats: vi.fn().mockResolvedValue(scoped({ 'trigger-1': [] })),
    });

    const getTriggers = getTriggersUseCase(triggerRepo, eventRepo);
    await getTriggers({ interval: '1h' }, undefined, 'tenant:acme');

    expect(triggerRepo.getAll).toHaveBeenCalledWith(undefined, 'tenant:acme');
    expect(eventRepo.getScopedStats).toHaveBeenCalledWith({ owner: 'tenant:acme' }, { interval: '1h' });
  });

  it('maps the All workspace list (owner=all) to the scope=all stats scope', async () => {
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockResolvedValue([mockTriggers[0]]),
    });
    const eventRepo = makeEventRepo({
      getScopedStats: vi.fn().mockResolvedValue(scoped({ 'trigger-1': [] })),
    });

    await getTriggersUseCase(triggerRepo, eventRepo)({ interval: '1h' }, undefined, 'all');

    expect(triggerRepo.getAll).toHaveBeenCalledWith(undefined, 'all');
    expect(eventRepo.getScopedStats).toHaveBeenCalledWith({ scope: 'all' }, { interval: '1h' });
  });

  it('flags a trigger without entry as unavailable, distinct from a trigger with 0 events', async () => {
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockResolvedValue(mockTriggers),
    });
    const eventRepo = makeEventRepo({
      // trigger-1: readable, no events (empty entry). trigger-2: skipped (no entry).
      getScopedStats: vi.fn().mockResolvedValue(scoped({ 'trigger-1': [] }, ['trigger-2'])),
    });

    const result = await getTriggersUseCase(triggerRepo, eventRepo)({ interval: '1h' });

    expect(result[0].statsUnavailable).toBeUndefined();
    expect(result[0].count).toBe(0);
    expect(result[1].statsUnavailable).toBe(true);
  });

  it('keeps the list when the stats call fails, flagged unavailable instead of 0', async () => {
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockResolvedValue(mockTriggers),
    });
    const eventRepo = makeEventRepo({
      getScopedStats: vi.fn().mockRejectedValue(new Error('Stats unavailable')),
    });

    const result = await getTriggersUseCase(triggerRepo, eventRepo)({ interval: '1h' });

    expect(result).toHaveLength(mockTriggers.length);
    expect(result.every((trigger) => trigger.statsUnavailable && trigger.statsFailed)).toBe(true);
  });

  it('propagates error when trigger repository fails', async () => {
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockRejectedValue(new Error('Network error')),
    });
    const eventRepo = makeEventRepo();

    const getTriggers = getTriggersUseCase(triggerRepo, eventRepo);
    await expect(getTriggers()).rejects.toThrow('Network error');

    expect(eventRepo.getScopedStats).not.toHaveBeenCalled();
  });

  it('returns empty array without a stats call when no triggers exist', async () => {
    const triggerRepo = makeTriggerRepo({
      getAll: vi.fn().mockResolvedValue([]),
    });
    const eventRepo = makeEventRepo();

    const getTriggers = getTriggersUseCase(triggerRepo, eventRepo);
    const result = await getTriggers({ interval: '1h' });

    expect(result).toEqual([]);
    expect(eventRepo.getScopedStats).not.toHaveBeenCalled();
  });
});
