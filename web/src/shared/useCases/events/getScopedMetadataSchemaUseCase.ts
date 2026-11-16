import { ScopedMetadataSchema } from '@/domain/entities/Event';
import { EventRepository, EventsScope } from '@/domain/repositories/EventRepository';

export const getScopedMetadataSchemaUseCase = (eventRepository: EventRepository) => {
  return async (scope: EventsScope): Promise<ScopedMetadataSchema> => {
    return eventRepository.getScopedMetadataSchema(scope);
  };
};
