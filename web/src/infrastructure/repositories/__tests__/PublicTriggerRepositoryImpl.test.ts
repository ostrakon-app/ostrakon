import { publicTriggerApi } from '../../api/publicTriggerApi';
import { PublicTriggerRepositoryImpl } from '../PublicTriggerRepositoryImpl';

vi.mock('../../api/publicTriggerApi', () => ({
  publicTriggerApi: { getScopedStats: vi.fn() },
}));

const ids = (n: number, from = 0) => Array.from({ length: n }, (_, i) => `t-${from + i}`);

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(publicTriggerApi.getScopedStats).mockImplementation(async (triggerIds) => ({
    triggers: Object.fromEntries(triggerIds.map((id) => [id, []])),
    skippedTriggerIds: [],
    truncated: false,
  }));
});

describe('PublicTriggerRepositoryImpl.getScopedStats', () => {
  it('sends up to 50 ids in a single request', async () => {
    const result = await new PublicTriggerRepositoryImpl().getScopedStats(ids(50), { interval: '1h' });

    expect(publicTriggerApi.getScopedStats).toHaveBeenCalledTimes(1);
    expect(Object.keys(result.triggers)).toHaveLength(50);
  });

  it('chunks more than 50 ids by 50 and merges the answers', async () => {
    vi.mocked(publicTriggerApi.getScopedStats).mockImplementation(async (triggerIds) => ({
      triggers: Object.fromEntries(triggerIds.filter((id) => id !== 't-60').map((id) => [id, []])),
      skippedTriggerIds: triggerIds.filter((id) => id === 't-60'),
      truncated: false,
    }));

    const result = await new PublicTriggerRepositoryImpl().getScopedStats(ids(120), { interval: '1h' });

    expect(publicTriggerApi.getScopedStats).toHaveBeenCalledTimes(3);
    expect(vi.mocked(publicTriggerApi.getScopedStats).mock.calls.map(([chunk]) => chunk.length)).toEqual([
      50, 50, 20,
    ]);
    expect(Object.keys(result.triggers)).toHaveLength(119);
    expect(result.skippedTriggerIds).toEqual(['t-60']);
  });
});
