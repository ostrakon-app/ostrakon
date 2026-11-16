import { EventsScope } from '@/domain/repositories/EventRepository';

/**
 * Scope of the Events page: the single place that maps the page state to the
 * `GET /events*` selector.
 *
 * - a `?trigger=` selection reads that trigger (`trigger_ids`, 50 max: the page
 *   only ever selects one);
 * - otherwise the whole overview (`scope=all`), which is what the page showed
 *   before scopes existed (every trigger the caller can read).
 *
 * The workspace mapping (`owner=personal|tenant:<id>`) plugs in here.
 */
export function resolveEventsScope(triggerId: string | null): EventsScope {
  return triggerId ? { triggerIds: [triggerId] } : { scope: 'all' };
}
