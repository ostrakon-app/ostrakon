import { TriggerEventsResponse, TriggerEventsParams } from '../../../domain/entities/Event';
import { EventRepository } from '../../../domain/repositories/EventRepository';

export const getTriggerEventsUseCase = (eventRepository: EventRepository) => {
  return async (triggerId: string, params?: TriggerEventsParams): Promise<TriggerEventsResponse> => {
    return eventRepository.getEvents(triggerId, params);
  };
};
