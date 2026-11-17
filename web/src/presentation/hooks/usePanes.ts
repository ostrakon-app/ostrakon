import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { BreakdownParams, ScopedBreakdown } from '../../domain/entities/Event';
import {
  CreatePaneRequest,
  PaneConfig,
  PaneScopeType,
  PaneWindow,
  resolvePaneWindow,
  UpdatePaneRequest,
} from '../../domain/entities/Pane';
import { eventRepository, paneRepository } from '../../infrastructure/repositories';
import { getScopedBreakdownUseCase } from '../../shared/useCases/events';

export const PANES_QUERY_KEY = ['panes'];
export const PINNED_PANES_QUERY_KEY = [...PANES_QUERY_KEY, 'pinned'];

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


// Values the server keeps per axis: what the richest viz draws (12 bars or stack
// columns, 15 table rows) so the charts never cut on their own. The rest of the
// events stay in the breakdown's total.
const BREAKDOWN_LIMIT = 15;
const BREAKDOWN_CROSS_LIMIT = 12;

/**
 * The aggregation a pane draws, as the breakdown endpoint takes it. The punch
 * card is always weekday x hour, whatever the dimension; only the heatmap and the
 * stack read the cross axis.
 */
export function paneBreakdownParams(
  config: PaneConfig,
  tz?: string,
  pageWindow?: PaneWindow,
): BreakdownParams {
  const filter =
    config.filters && Object.keys(config.filters).length > 0
      ? JSON.stringify(config.filters)
      : undefined;
  const base = { ...resolvePaneWindow(config, pageWindow), filter, tz };
  if (config.viz === 'punchcard') {
    return { ...base, dimension: 'weekday', cross: 'hour' };
  }
  if (config.cross && (config.viz === 'heatmap' || config.viz === 'stack')) {
    return { ...base, dimension: config.dimension, cross: config.cross, limit: BREAKDOWN_CROSS_LIMIT };
  }
  return { ...base, dimension: config.dimension, limit: BREAKDOWN_LIMIT };
}

const browserTimeZone = (): string | undefined => {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone;
  } catch {
    return undefined;
  }
};

/**
 * Exact figures of a pane over its whole range, computed by the API
 * (`GET /events/breakdown`): a trigger pane reads its trigger, a group pane the
 * group. The map reads the geo endpoint instead, so it loads nothing here.
 */
export function usePaneBreakdown(
  scope: { type: PaneScopeType; id: string } | undefined,
  config: PaneConfig,
  pageWindow?: PaneWindow,
): { breakdown: ScopedBreakdown | undefined; isLoading: boolean } {
  const params = paneBreakdownParams(config, browserTimeZone(), pageWindow);
  const query = useQuery({
    queryKey: ['pane-breakdown', scope?.type, scope?.id, params],
    queryFn: () =>
      getScopedBreakdownUseCase(eventRepository)(
        scope?.type === 'group' ? { groupId: scope.id } : { triggerIds: [scope?.id as string] },
        params,
      ),
    enabled: !!scope && config.viz !== 'map',
  });
  return { breakdown: query.data, isLoading: query.isLoading };
}
