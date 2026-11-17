import { BreakdownParams, ScopedBreakdown } from '@/domain/entities/Event';
import { EventRepository, EventsScope } from '@/domain/repositories/EventRepository';

export const getScopedBreakdownUseCase = (eventRepository: EventRepository) => {
  return async (scope: EventsScope, params: BreakdownParams): Promise<ScopedBreakdown> => {
    return eventRepository.getScopedBreakdown(scope, params);
  };
};
