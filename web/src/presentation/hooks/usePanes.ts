import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { BreakdownParams, ScopedBreakdown } from '../../domain/entities/Event';
import {
  CreatePaneRequest,
  Pane,
  PaneConfig,
  PaneScopeType,
  PaneWidth,
  PaneWindow,
  resolvePaneWindow,
  UpdatePaneRequest,
} from '../../domain/entities/Pane';
import { eventRepository, paneRepository, publicTriggerRepository } from '../../infrastructure/repositories';
import { getScopedBreakdownUseCase } from '../../shared/useCases/events';

export const PANES_QUERY_KEY = ['panes'];
export const ACCOUNT_PANES_QUERY_KEY = [...PANES_QUERY_KEY, 'account'];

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

export function useAccountPanes(options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: ACCOUNT_PANES_QUERY_KEY,
    queryFn: () => paneRepository.listByAccount(),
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

const scopeKey = (scopeType: PaneScopeType, scopeId: string) => [
  ...PANES_QUERY_KEY,
  scopeType,
  scopeId,
];

/**
 * Applies `patch` to the cached pane lists right away and hands back a rollback.
 * The mutation then confirms (or the rollback restores) what the server says.
 */
function patchPaneCache(
  queryClient: ReturnType<typeof useQueryClient>,
  patch: (panes: Pane[]) => Pane[],
) {
  const snapshots = queryClient.getQueriesData<Pane[]>({ queryKey: PANES_QUERY_KEY });
  for (const [key, panes] of snapshots) {
    if (Array.isArray(panes)) queryClient.setQueryData(key, patch(panes));
  }
  return () => {
    for (const [key, panes] of snapshots) queryClient.setQueryData(key, panes);
  };
}

/** The panes in the order of `ids`; panes not listed keep their order after them. */
export const orderPanes = (panes: Pane[], ids: string[]): Pane[] => {
  const byId = new Map(panes.map((pane) => [pane.id, pane]));
  const listed = ids.flatMap((id) => byId.get(id) ?? []);
  const rest = panes.filter((pane) => !ids.includes(pane.id));
  return [...listed, ...rest].map((pane, position) => ({ ...pane, position }));
};

/**
 * Saves the display order of a scope's panes in one request. The cache follows
 * the new order immediately; an error puts the previous order back.
 */
export function useReorderPanes() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({
      scopeType,
      scopeId,
      ids,
    }: {
      scopeType: PaneScopeType;
      scopeId: string;
      ids: string[];
    }) => paneRepository.reorder(scopeType, scopeId, ids),
    onMutate: async ({ scopeType, scopeId, ids }) => {
      await queryClient.cancelQueries({ queryKey: PANES_QUERY_KEY });
      const key = scopeKey(scopeType, scopeId);
      const previous = queryClient.getQueryData<Pane[]>(key);
      if (previous) queryClient.setQueryData(key, orderPanes(previous, ids));
      return { key, previous };
    },
    onError: (_error, _vars, context) => {
      if (context?.previous) queryClient.setQueryData(context.key, context.previous);
    },
    onSettled: () => {
      queryClient.invalidateQueries({ queryKey: PANES_QUERY_KEY });
    },
  });
}

/** Switches a pane between half and full width, optimistically. */
export function useSetPaneWidth() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ id, width }: { id: string; width: PaneWidth }) =>
      paneRepository.update(id, { width }),
    onMutate: async ({ id, width }) => {
      await queryClient.cancelQueries({ queryKey: PANES_QUERY_KEY });
      return {
        rollback: patchPaneCache(queryClient, (panes) =>
          panes.map((pane) => (pane.id === id ? { ...pane, width } : pane)),
        ),
      };
    },
    onError: (_error, _vars, context) => {
      context?.rollback();
    },
    onSettled: () => {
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
  const base = { ...resolvePaneWindow(config, pageWindow), filter, tz, measure: config.measure };
  if (config.viz === 'punchcard') {
    return { ...base, dimension: 'weekday', cross: 'hour' };
  }
  if (config.cross && (config.viz === 'heatmap' || config.viz === 'stack')) {
    return {
      ...base,
      dimension: config.dimension,
      cross: config.cross,
      limit: BREAKDOWN_CROSS_LIMIT,
    };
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

// The API lets one IP run 2 public pane reads at once (publicStatsLimiter); more get a 429.
const MAX_PUBLIC_PANE_REQUESTS = 2;
const MAX_PUBLIC_PANE_RETRIES = 3;
let publicPaneInFlight = 0;
const publicPaneQueue: Array<() => void> = [];

/**
 * Runs `task` once a slot is free: never more than MAX_PUBLIC_PANE_REQUESTS at a time.
 * A read aborted while it waits leaves the queue and its task never runs.
 * A read already sent is not aborted: the API does not cancel its work when the
 * client disconnects and keeps counting it until it finishes, so freeing its slot
 * early would only get the next read a 429.
 */
async function withPublicPaneSlot<T>(signal: AbortSignal, task: () => Promise<T>): Promise<T> {
  if (publicPaneInFlight >= MAX_PUBLIC_PANE_REQUESTS) {
    await new Promise<void>((resolve, reject) => {
      const start = () => {
        signal.removeEventListener('abort', leave);
        resolve();
      };
      const leave = () => {
        publicPaneQueue.splice(publicPaneQueue.indexOf(start), 1);
        reject(signal.reason);
      };
      publicPaneQueue.push(start);
      signal.addEventListener('abort', leave, { once: true });
    });
  } else {
    publicPaneInFlight += 1;
  }
  try {
    // The abort may land between the slot being handed over and this line.
    signal.throwIfAborted();
    return await task();
  } finally {
    // Hand the slot straight to the next waiter, or free it.
    const next = publicPaneQueue.shift();
    if (next) next();
    else publicPaneInFlight -= 1;
  }
}

const isRateLimited = (error: unknown): boolean => (error as { status?: number } | null)?.status === 429;

// Exponential backoff with jitter: about 1 s, 2 s, 4 s.
const publicPaneRetryDelay = (attempt: number): number =>
  1000 * 2 ** attempt + Math.random() * 500;

/**
 * Figures of a public pane (`GET /public/panes/:id/data`), no session needed. The
 * API computes them from the stored config: only the window and the time zone are
 * sent, and it clamps the window to the last 30 days. The map reads the public geo
 * endpoint instead. Reads share a small limiter (the API allows 2 at once per IP)
 * and only a 429 is retried, with backoff; other errors are final.
 */
export function usePublicPaneBreakdown(
  paneId: string | undefined,
  config: PaneConfig,
  pageWindow?: PaneWindow,
): { breakdown: ScopedBreakdown | undefined; isLoading: boolean; error: unknown } {
  const { from, to } = resolvePaneWindow(config, pageWindow);
  const tz = browserTimeZone();
  const query = useQuery({
    queryKey: ['public-pane-data', paneId, from, to, tz],
    // Reading `signal` lets React Query drop a still queued read once no pane observes it.
    queryFn: ({ signal }) =>
      withPublicPaneSlot(signal, () =>
        publicTriggerRepository.getPaneData(paneId as string, { from, to, tz }),
      ),
    enabled: !!paneId && config.viz !== 'map',
    retry: (failureCount, error) => isRateLimited(error) && failureCount < MAX_PUBLIC_PANE_RETRIES,
    retryDelay: publicPaneRetryDelay,
    refetchOnWindowFocus: false,
  });
  return { breakdown: query.data, isLoading: query.isLoading, error: query.error };
}
