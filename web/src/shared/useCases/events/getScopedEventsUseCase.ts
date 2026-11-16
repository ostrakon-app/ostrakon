import { ScopedEventsResponse, TriggerEventsParams } from '../../../domain/entities/Event';
import { EventRepository, EventsScope } from '../../../domain/repositories/EventRepository';

export const getScopedEventsUseCase = (eventRepository: EventRepository) => {
  return async (scope: EventsScope, params?: TriggerEventsParams): Promise<ScopedEventsResponse> => {
    return eventRepository.getScopedEvents(scope, params);
  };
};
