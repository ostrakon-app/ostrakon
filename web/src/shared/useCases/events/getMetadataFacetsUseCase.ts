import { MetadataFacets, MetadataFacetsParams } from '@/domain/entities/Event';
import { EventRepository } from '@/domain/repositories/EventRepository';

export const getMetadataFacetsUseCase = (eventRepository: EventRepository) => {
  return async (triggerId: string, params: MetadataFacetsParams): Promise<MetadataFacets> => {
    return eventRepository.getMetadataFacets(triggerId, params);
  };
};
