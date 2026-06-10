import { StatsResponse } from '@/domain/entities/Stats';
import { EventRepository, StatsParams } from '@/domain/repositories/EventRepository';

export const getStatsUseCase = (eventRepository: EventRepository) => {
  return async (triggerId: string, params?: StatsParams): Promise<StatsResponse> => {
    return eventRepository.getStats(triggerId, params);
  };
};
