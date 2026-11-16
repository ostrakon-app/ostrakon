import {
  EventRepository,
  EventsCsvExport,
  ExportEventsParams,
} from '../../../domain/repositories/EventRepository';

export const exportTriggerEventsUseCase = (eventRepository: EventRepository) => {
  return async (triggerId: string, params?: ExportEventsParams): Promise<EventsCsvExport> => {
    return eventRepository.exportEventsCsv(triggerId, params);
  };
};
