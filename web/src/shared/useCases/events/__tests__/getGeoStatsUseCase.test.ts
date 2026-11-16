import type { EventRepository } from '@/domain/repositories/EventRepository';
import { getGeoStatsUseCase } from '../getGeoStatsUseCase';

describe('getGeoStatsUseCase', () => {
  it('delegates to repository.getGeo with the trigger id and params', async () => {
    const geo = { countries: { FR: 2 }, cities: [] };
    const repo = { getGeo: vi.fn().mockResolvedValue(geo) } as unknown as EventRepository;

    const result = await getGeoStatsUseCase(repo)('trigger-1', { from: 'now-24h' });

    expect(repo.getGeo).toHaveBeenCalledWith('trigger-1', { from: 'now-24h' });
    expect(result).toBe(geo);
  });
});
