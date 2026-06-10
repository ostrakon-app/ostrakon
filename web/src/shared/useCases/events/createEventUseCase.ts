import { EventRepository } from '@/domain/repositories/EventRepository';

export const createEventUseCase = (eventRepository: EventRepository) => {
  return async (triggerId: string, metadata?: Record<string, unknown>): Promise<void> => {
    await eventRepository.create(triggerId, metadata);
  };
};
