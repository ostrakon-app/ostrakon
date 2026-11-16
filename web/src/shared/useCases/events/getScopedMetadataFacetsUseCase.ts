import { MetadataFacetsParams, ScopedMetadataFacets } from '@/domain/entities/Event';
import { EventRepository, EventsScope } from '@/domain/repositories/EventRepository';

export const getScopedMetadataFacetsUseCase = (eventRepository: EventRepository) => {
  return async (scope: EventsScope, params: MetadataFacetsParams): Promise<ScopedMetadataFacets> => {
    return eventRepository.getScopedMetadataFacets(scope, params);
  };
};
