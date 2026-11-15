import { TriggerWithStats } from '@/domain/entities/Trigger';
import { enrichTriggerWithStats } from '@/domain/models/triggerModel';
import type { EventRepository, StatsParams } from '@/domain/repositories/EventRepository';
import type { TriggerRepository } from '@/domain/repositories/TriggerRepository';

export const getTriggersUseCase = (
  triggerRepository: TriggerRepository,
  eventRepository: EventRepository
) => {
  return async (
    statsParams?: StatsParams,
    tags?: string,
    owner?: string
  ): Promise<TriggerWithStats[]> => {
    const triggers = await triggerRepository.getAll(tags, owner);

    // No stats params means callers only need the trigger list (e.g. the app
    // shell). Skip the per-trigger stats fan-out entirely.
    if (!statsParams) {
      return triggers.map((trigger) => enrichTriggerWithStats(trigger, []));
    }

    const triggersWithStats = await Promise.all(
      triggers.map(async (trigger) => {
        try {
          const stats = await eventRepository.getStats(trigger.id, statsParams);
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
