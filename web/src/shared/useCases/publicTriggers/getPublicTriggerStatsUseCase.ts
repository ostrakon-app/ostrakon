import { StatsResponse } from '@/domain/entities/Stats';
import { StatsParams } from '@/domain/repositories/EventRepository';
import { PublicTriggerRepository } from '@/domain/repositories/PublicTriggerRepository';

export const getPublicTriggerStatsUseCase = (
  publicTriggerRepository: PublicTriggerRepository
) => {
  return async (id: string, params?: StatsParams): Promise<StatsResponse> => {
    return publicTriggerRepository.getStats(id, params);
  };
};
