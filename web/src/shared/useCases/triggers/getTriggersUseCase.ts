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
    // shell). Skip the stats call entirely.
    if (!statsParams) {
      return triggers.map((trigger) => enrichTriggerWithStats(trigger, []));
    }
    if (triggers.length === 0) return [];

    // One call for the whole list, scoped like the list itself (the workspace
    // owner, or every workspace for the unscoped list). `owner=all` lists what
    // `scope=all` covers for stats, so it maps to that scope: the stats
    // endpoint has no `owner=all`. A failure is not swallowed: the query errors
    // instead of showing flat sparklines.
    const stats = await eventRepository.getScopedStats(
      owner && owner !== 'all' ? { owner } : { scope: 'all' },
      statsParams
    );

    // A trigger the call returned no entry for (skipped, or past the cap) is
    // unknown, not a trigger with 0 events.
    return triggers.map((trigger) => {
      const buckets = stats.triggers[trigger.id];
      return buckets
        ? enrichTriggerWithStats(trigger, buckets)
        : { ...enrichTriggerWithStats(trigger, []), statsUnavailable: true };
    });
  };
};
