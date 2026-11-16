import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useMemo } from 'react';
import { TriggerEvent } from '../../domain/entities/Event';
import {
  CreatePaneRequest,
  Pane,
  PaneRange,
  PaneScopeType,
  PANE_RANGE_TO_FROM,
  UpdatePaneRequest,
} from '../../domain/entities/Pane';
import { eventRepository, paneRepository } from '../../infrastructure/repositories';

export const PANES_QUERY_KEY = ['panes'];
export const PINNED_PANES_QUERY_KEY = [...PANES_QUERY_KEY, 'pinned'];

// Pinned panes are small aggregates; cap the raw events fetched per scope so a
// busy trigger cannot flood the dashboard.
const PANE_EVENT_LIMIT = 500;

// `GET /events` caps a page at 200: a group pane reads one page of the group.
const GROUP_PANE_EVENT_LIMIT = 200;

export function usePanes(scopeType: PaneScopeType, scopeId: string | undefined) {
  return useQuery({
    queryKey: [...PANES_QUERY_KEY, scopeType, scopeId],
    queryFn: () =>
      scopeType === 'trigger'
        ? paneRepository.listByTrigger(scopeId as string)
        : paneRepository.listByGroup(scopeId as string),
    enabled: !!scopeId,
  });
}

export function usePinnedPanes(options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: PINNED_PANES_QUERY_KEY,
    queryFn: () => paneRepository.listPinned(),
    enabled: options.enabled ?? true,
  });
}

export function useCreatePane() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (data: CreatePaneRequest) => paneRepository.create(data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: PANES_QUERY_KEY });
    },
  });
}

export function useUpdatePane() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ id, data }: { id: string; data: UpdatePaneRequest }) =>
      paneRepository.update(id, data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: PANES_QUERY_KEY });
    },
  });
}

export function useDeletePane() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (id: string) => paneRepository.delete(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: PANES_QUERY_KEY });
    },
  });
}

export function usePinPane() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ id, pinned }: { id: string; pinned?: boolean }) =>
      paneRepository.pin(id, pinned),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: PANES_QUERY_KEY });
    },
  });
}

interface PaneEvents {
  events: TriggerEvent[];
  isLoading: boolean;
  /** True when a group pane only holds part of the group's events (one page, or a truncated scope). */
  isSampled: boolean;
}

const EMPTY_EVENTS: TriggerEvent[] = [];

/**
 * Load the raw events a pane aggregates. Trigger panes hit the events endpoint
 * directly; group panes read one `GET /events?group_id=` page, whatever the
 * number of triggers.
 */
export function usePaneEvents(pane: Pane): PaneEvents {
  const range: PaneRange = pane.config.range;
  const from = PANE_RANGE_TO_FROM[range];
  const filter =
    pane.config.filters && Object.keys(pane.config.filters).length > 0
      ? JSON.stringify(pane.config.filters)
      : undefined;

  const triggerQuery = useQuery({
    queryKey: ['pane-events', 'trigger', pane.scopeId, range, filter],
    queryFn: () =>
      eventRepository.getEvents(pane.scopeId, {
        from,
        filter,
        sort: 'desc',
        limit: PANE_EVENT_LIMIT,
      }),
    enabled: pane.scopeType === 'trigger',
  });

  const groupQuery = useQuery({
    queryKey: ['pane-events', 'group', pane.scopeId, range, filter],
    queryFn: () =>
      eventRepository.getScopedEvents(
        { groupId: pane.scopeId },
        { from, filter, sort: 'desc', limit: GROUP_PANE_EVENT_LIMIT },
      ),
    enabled: pane.scopeType === 'group',
  });

  const events = useMemo<TriggerEvent[]>(() => {
    if (pane.scopeType === 'trigger') return triggerQuery.data?.events ?? EMPTY_EVENTS;
    return groupQuery.data?.events ?? EMPTY_EVENTS;
  }, [pane.scopeType, triggerQuery.data, groupQuery.data]);

  const isLoading = pane.scopeType === 'trigger' ? triggerQuery.isLoading : groupQuery.isLoading;

  return {
    events,
    isLoading,
    isSampled:
      pane.scopeType === 'group' && !!groupQuery.data && (groupQuery.data.hasMore || groupQuery.data.truncated),
  };
}
