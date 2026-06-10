import { TriggerWithStats } from '@/domain/entities/Trigger';
import { enrichTriggerWithStats } from '@/domain/models/triggerModel';
import { EventRepository } from '@/domain/repositories/EventRepository';
import { TriggerRepository } from '@/domain/repositories/TriggerRepository';

export const getTriggersUseCase = (
  triggerRepository: TriggerRepository,
  eventRepository: EventRepository
) => {
  return async (statsInterval: string = '1h', tags?: string): Promise<TriggerWithStats[]> => {
    const triggers = await triggerRepository.getAll(tags);

    const triggersWithStats = await Promise.all(
      triggers.map(async (trigger) => {
        try {
          const stats = await eventRepository.getStats(trigger.id, { interval: statsInterval });
          return enrichTriggerWithStats(trigger, stats.buckets);
        } catch {
          console.warn(`Failed to fetch stats for trigger ${trigger.id}`);
          return enrichTriggerWithStats(trigger, []);
        }
      })
    );

    return triggersWithStats;
  };
};
