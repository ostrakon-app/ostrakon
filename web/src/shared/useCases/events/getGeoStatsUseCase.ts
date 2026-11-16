import { GeoParams, GeoStats } from '@/domain/entities/Geo';
import { EventRepository } from '@/domain/repositories/EventRepository';

export const getGeoStatsUseCase = (eventRepository: EventRepository) => {
  return async (triggerId: string, params?: GeoParams): Promise<GeoStats> => {
    return eventRepository.getGeo(triggerId, params);
  };
};
