import { TriggerWithStats } from '@/domain/entities/Trigger';
import { enrichTriggerWithStats } from '@/domain/models/triggerModel';
import { EventRepository, StatsParams } from '@/domain/repositories/EventRepository';
import { TriggerRepository } from '@/domain/repositories/TriggerRepository';

export const getTriggerDetailsUseCase = (
  triggerRepository: TriggerRepository,
  eventRepository: EventRepository
) => {
  return async (triggerId: string, statsParams?: StatsParams): Promise<TriggerWithStats> => {
    const trigger = await triggerRepository.getById(triggerId);

    try {
      const stats = await eventRepository.getStats(triggerId, statsParams);
      return enrichTriggerWithStats(trigger, stats.buckets);
    } catch {
      return enrichTriggerWithStats(trigger, []);
    }
  };
};
