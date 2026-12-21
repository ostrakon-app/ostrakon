import { PublicTrigger } from '@/domain/entities/Trigger';
import { PublicTriggerRepository } from '@/domain/repositories/PublicTriggerRepository';
import { getPublicTriggersUseCase } from '../getPublicTriggersUseCase';

const makeTrigger = (id: string): PublicTrigger => ({
  id,
  name: id,
  color: null,
  tags: [],
  owner: 'Ostrakon',
  ownerType: 'system',
  allowPublicEvents: true,
  eventMode: 'both',
  maxBatchSize: null,
  totalEvents: 42,
});

const makeRepo = (
  triggers: PublicTrigger[],
  overrides: Partial<PublicTriggerRepository> = {}
): PublicTriggerRepository => ({
  getAll: vi.fn().mockResolvedValue({ triggers, total: triggers.length, limit: 50, offset: 0 }),
  getById: vi.fn(),
  getStats: vi.fn(),
  getScopedStats: vi.fn(),
  getEvents: vi.fn(),
  getPanes: vi.fn(),
  getPaneData: vi.fn(),
  getGeo: vi.fn(),
  createEvent: vi.fn(),
  ...overrides,
});

describe('getPublicTriggersUseCase', () => {
  it('loads the stats of a list of 30 triggers with one request', async () => {
    const triggers = Array.from({ length: 30 }, (_, i) => makeTrigger(`t-${i}`));
    const repo = makeRepo(triggers, {
      getScopedStats: vi.fn().mockResolvedValue({
        triggers: Object.fromEntries(triggers.map((t) => [t.id, [{ time: '2026-01-01T00:00:00Z', count: 2 }]])),
        skippedTriggerIds: [],
        truncated: false,
      }),
    });

    const result = await getPublicTriggersUseCase(repo)({ timeRange: '24h' });

    expect(repo.getScopedStats).toHaveBeenCalledTimes(1);
    expect(vi.mocked(repo.getScopedStats).mock.calls[0][0]).toHaveLength(30);
    expect(repo.getStats).not.toHaveBeenCalled();
    expect(result.triggers).toHaveLength(30);
    expect(result.triggers[0].count).toBe(2);
  });

  it('makes no stats call when stats are skipped', async () => {
    const repo = makeRepo([makeTrigger('t-1')]);

    const result = await getPublicTriggersUseCase(repo)({ params: {}, skipStats: true });

    expect(repo.getScopedStats).not.toHaveBeenCalled();
    expect(repo.getStats).not.toHaveBeenCalled();
    expect(result.triggers[0].count).toBe(42);
    expect(result.triggers[0].statsUnavailable).toBeUndefined();
  });

  it('flags a skipped trigger as unavailable, distinct from one with 0 events', async () => {
    const repo = makeRepo([makeTrigger('t-1'), makeTrigger('t-2')], {
      getScopedStats: vi.fn().mockResolvedValue({
        triggers: { 't-1': [] },
        skippedTriggerIds: ['t-2'],
        truncated: false,
      }),
    });

    const result = await getPublicTriggersUseCase(repo)({ timeRange: '24h' });

    expect(result.triggers[0].count).toBe(0);
    expect(result.triggers[0].statsUnavailable).toBeUndefined();
    expect(result.triggers[1].statsUnavailable).toBe(true);
  });

  it('keeps the list when the stats call fails, flagged unavailable instead of 0', async () => {
    const repo = makeRepo([makeTrigger('t-1'), makeTrigger('t-2')], {
      getScopedStats: vi.fn().mockRejectedValue(new Error('rate limited')),
    });

    const result = await getPublicTriggersUseCase(repo)({ timeRange: '24h' });

    expect(result.statsError).toBe(true);
    expect(result.triggers).toHaveLength(2);
    expect(result.triggers.every((trigger) => trigger.statsUnavailable)).toBe(true);
    expect(result.triggers[0].totalEvents).toBe(42);
  });

  it('reports a successful stats call without error and exposes truncated', async () => {
    const repo = makeRepo([makeTrigger('t-1')], {
      getScopedStats: vi.fn().mockResolvedValue({
        triggers: { 't-1': [] },
        skippedTriggerIds: [],
        truncated: true,
      }),
    });

    const result = await getPublicTriggersUseCase(repo)({ timeRange: '24h' });

    expect(result.statsError).toBe(false);
    expect(result.statsTruncated).toBe(true);
  });

  it('does not report a stats error when stats are skipped', async () => {
    const repo = makeRepo([makeTrigger('t-1')]);

    const result = await getPublicTriggersUseCase(repo)({ params: {}, skipStats: true });

    expect(result.statsError).toBe(false);
    expect(result.statsTruncated).toBe(false);
  });

  it('makes no stats call for an empty page', async () => {
    const repo = makeRepo([]);

    await getPublicTriggersUseCase(repo)({ timeRange: '24h' });

    expect(repo.getScopedStats).not.toHaveBeenCalled();
  });
});
