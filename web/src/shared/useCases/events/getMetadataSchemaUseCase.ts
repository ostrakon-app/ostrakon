import { MetadataSchemaResponse } from '@/domain/entities/Event';
import { EventRepository } from '@/domain/repositories/EventRepository';

export const getMetadataSchemaUseCase = (eventRepository: EventRepository) => {
  return async (triggerId: string): Promise<MetadataSchemaResponse> => {
    return eventRepository.getMetadataSchema(triggerId);
  };
};
