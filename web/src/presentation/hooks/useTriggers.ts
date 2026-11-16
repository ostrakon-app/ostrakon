import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { TransferTriggerRequest } from '../../domain/entities/Tenant';
import { TriggerWithStats, CreateTriggerRequest, UpdateTriggerRequest } from '../../domain/entities/Trigger';
import type { StatsParams } from '../../domain/repositories/EventRepository';
import { triggerApi } from '../../infrastructure/api/triggerApi';
import { triggerRepository, eventRepository } from '../../infrastructure/repositories';
import { events, track } from '../../lib/umami';
import { TimeRange, TIME_RANGE_TO_FROM, TIME_RANGE_TO_INTERVAL } from '../../shared/constants/config';
import { CustomDateRange, calculateCustomInterval, formatDateForApi } from '../../shared/types/dateRange';
import { createEventUseCase } from '../../shared/useCases/events';
import {
  getTriggersUseCase,
  getTriggerDetailsUseCase,
  createTriggerUseCase,
  updateTriggerUseCase,
  deleteTriggerUseCase,
} from '../../shared/useCases/triggers';
import { ownerFilterFromWorkspace } from '../../shared/useCases/workspace';
import { useWorkspaceStore } from '../stores/workspaceStore';
import { TRIGGER_ACCESS_QUERY_KEY } from './useTriggerAccess';
import { TRIGGER_EVENTS_QUERY_KEY } from './useTriggerEvents';
import { fallbackToPersonalWorkspace, isForbiddenError } from './workspaceFallback';

export const TRIGGERS_QUERY_KEY = ['triggers'];

export function useTriggers(tags?: string, statsParams?: StatsParams) {
  const { t } = useTranslation('common');
  const activeWorkspaceId = useWorkspaceStore((s) => s.activeWorkspaceId);
  const owner = ownerFilterFromWorkspace(activeWorkspaceId);
  const getTriggers = getTriggersUseCase(triggerRepository, eventRepository);

  return useQuery({
    queryKey: [...TRIGGERS_QUERY_KEY, { tags, owner, ...(statsParams ?? {}) }],
    queryFn: async () => {
      try {
        return await getTriggers(statsParams, tags, owner);
      } catch (err) {
        if (isForbiddenError(err) && fallbackToPersonalWorkspace(activeWorkspaceId, t('workspace.lostAccess'))) {
          return [];
        }
        throw err;
      }
    },
  });
}

// Unscoped list for pages that are intentionally cross-workspace (the global
// events explorer). Skips the owner filter and the 403→personal fallback.
export function useTriggersUnscoped(tags?: string, statsParams?: StatsParams) {
  const getTriggers = getTriggersUseCase(triggerRepository, eventRepository);

  return useQuery({
    queryKey: [...TRIGGERS_QUERY_KEY, { tags, ...(statsParams ?? {}) }],
    queryFn: () => getTriggers(statsParams, tags),
  });
}

export function useTrigger(
  triggerId: string,
  timeRange: TimeRange = '24h',
  customRange?: CustomDateRange | null,
  intervalOverride?: string
) {
  const getTriggerDetails = getTriggerDetailsUseCase(triggerRepository, eventRepository);

  // Resolve the interval for every caller, including the ones that only pass a
  // range, so the cache key is stable across `useTrigger` call sites.
  const interval =
    intervalOverride ??
    (timeRange === 'custom'
      ? customRange
        ? calculateCustomInterval(customRange.from, customRange.to)
        : undefined
      : TIME_RANGE_TO_INTERVAL[timeRange]);

  return useQuery({
    queryKey: [
      'trigger',
      triggerId,
      timeRange,
      customRange?.from?.toISOString(),
      customRange?.to?.toISOString(),
      interval,
    ],
    queryFn: () => {
      const from =
        timeRange === 'custom' && customRange
          ? formatDateForApi(customRange.from)
          : TIME_RANGE_TO_FROM[timeRange as Exclude<TimeRange, 'custom'>];

      return getTriggerDetails(triggerId, { from, interval });
    },
    enabled: !!triggerId && (timeRange !== 'custom' || !!customRange),
    placeholderData: keepPreviousData,
  });
}

export function useCreateTrigger() {
  const queryClient = useQueryClient();
  const createTrigger = createTriggerUseCase(triggerRepository);

  return useMutation({
    mutationFn: (data: CreateTriggerRequest) => createTrigger(data),
    onSuccess: (_, data) => {
      track(events.triggerCreate, { mode: data.event_mode ?? 'default', public: String(data.allow_public_events ?? false) });
      queryClient.invalidateQueries({ queryKey: TRIGGERS_QUERY_KEY });
    },
  });
}

export function useUpdateTrigger() {
  const queryClient = useQueryClient();
  const updateTrigger = updateTriggerUseCase(triggerRepository);

  return useMutation({
    mutationFn: ({ id, data }: { id: string; data: UpdateTriggerRequest }) =>
      updateTrigger(id, data),
    onSuccess: (_data, variables) => {
      queryClient.invalidateQueries({ queryKey: TRIGGERS_QUERY_KEY });
      queryClient.invalidateQueries({ queryKey: ['trigger', variables.id] });
    },
  });
}

export function useDeleteTrigger() {
  const queryClient = useQueryClient();
  const deleteTrigger = deleteTriggerUseCase(triggerRepository);

  return useMutation({
    mutationFn: (triggerId: string) => deleteTrigger(triggerId),
    onSuccess: () => {
      track(events.triggerDelete);
      queryClient.invalidateQueries({ queryKey: TRIGGERS_QUERY_KEY });
    },
  });
}

export function useTriggerEvent() {
  const queryClient = useQueryClient();
  const createEvent = createEventUseCase(eventRepository);

  return useMutation({
    mutationFn: ({ triggerId, metadata }: { triggerId: string; metadata?: Record<string, unknown> }) =>
      createEvent(triggerId, metadata),

    onMutate: async ({ triggerId }) => {
      // Cancel any outgoing refetches to prevent overwriting optimistic update
      await queryClient.cancelQueries({ queryKey: TRIGGERS_QUERY_KEY });
      await queryClient.cancelQueries({ queryKey: ['trigger', triggerId] });

      // Snapshot previous values for rollback
      const previousTriggers = queryClient.getQueryData<TriggerWithStats[]>(TRIGGERS_QUERY_KEY);
      const previousTrigger = queryClient.getQueriesData<TriggerWithStats>({
        queryKey: ['trigger', triggerId],
      });

      // Optimistic update: increment count in triggers list
      queryClient.setQueriesData<TriggerWithStats[]>(
        { queryKey: TRIGGERS_QUERY_KEY },
        (old) =>
          old?.map((t) => (t.id === triggerId ? { ...t, count: t.count + 1, totalEvents: t.totalEvents + 1 } : t))
      );

      // Optimistic update: increment count in single trigger view
      queryClient.setQueriesData<TriggerWithStats>(
        { queryKey: ['trigger', triggerId] },
        (old) => (old ? { ...old, count: old.count + 1, totalEvents: old.totalEvents + 1 } : old)
      );

      return { previousTriggers, previousTrigger };
    },

    onError: (_err, { triggerId: _triggerId }, context) => {
      // Rollback optimistic updates on error
      if (context?.previousTriggers) {
        queryClient.setQueryData(TRIGGERS_QUERY_KEY, context.previousTriggers);
      }
      if (context?.previousTrigger) {
        context.previousTrigger.forEach(([key, data]) => {
          queryClient.setQueryData(key, data);
        });
      }
    },

    onSuccess: (_data, { triggerId }) => {
      track(events.triggerFire);
      queryClient.invalidateQueries({ queryKey: [...TRIGGER_EVENTS_QUERY_KEY, triggerId] });
      // Invalidate trigger details so the chart/histogram refreshes with the new event bucket.
      queryClient.invalidateQueries({ queryKey: ['trigger', triggerId] });
    },
  });
}

export function useTransferTrigger() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ triggerId, data }: { triggerId: string; data: TransferTriggerRequest }) =>
      triggerApi.transfer(triggerId, data),
    onSuccess: (_, { triggerId }) => {
      queryClient.invalidateQueries({ queryKey: TRIGGERS_QUERY_KEY });
      queryClient.invalidateQueries({ queryKey: ['trigger', triggerId] });
      queryClient.invalidateQueries({ queryKey: [...TRIGGER_ACCESS_QUERY_KEY, triggerId] });
    },
  });
}
