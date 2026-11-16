import { EventsScope } from '@/domain/repositories/EventRepository';
import { ownerFilterFromWorkspace } from '@/shared/useCases/workspace';
import { ALL_WORKSPACE_ID } from '@/shared/workspace';

/**
 * Scope of the Events page: the single place that maps the page state to the
 * `GET /events*` selector.
 *
 * - a `?trigger=` selection reads that trigger (`trigger_ids`, 50 max: the page
 *   only ever selects one) and wins over the workspace;
 * - otherwise the active workspace: All is `scope=all`, Personal and an
 *   organization are `owner=personal|tenant:<id>`.
 *
 * All is mapped explicitly: `ownerFilterFromWorkspace('all')` is the lists
 * contract (`owner=all`), which the events endpoints do not accept.
 */
export function resolveEventsScope(triggerId: string | null, workspaceId: string): EventsScope {
  if (triggerId) return { triggerIds: [triggerId] };
  if (workspaceId === ALL_WORKSPACE_ID) return { scope: 'all' };
  return { owner: ownerFilterFromWorkspace(workspaceId) };
}
