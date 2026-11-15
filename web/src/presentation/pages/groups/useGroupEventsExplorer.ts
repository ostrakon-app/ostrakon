import { useQueries } from '@tanstack/react-query';
import { useMemo } from 'react';
import {
  MetadataFilters,
  MetadataSchemaResponse,
  TriggerEvent,
} from '@/domain/entities/Event';
import { Trigger } from '@/domain/entities/Trigger';
import { eventRepository } from '@/infrastructure/repositories';
import { useGroupTriggers } from '@/presentation/hooks/useGroups';
import { METADATA_SCHEMA_QUERY_KEY } from '@/presentation/hooks/useMetadataSchema';
import {
  mergeMetadataSchemas,
  sortEventsByTimeDesc,
} from '@/presentation/pages/events/eventsExplorerModel';
import { getMetadataSchemaUseCase, getTriggerEventsUseCase } from '@/shared/useCases/events';

// The REST API is trigger-scoped, so a group explorer fans out one query per
// group trigger and merges the pages, like the global events explorer.
const GROUP_EVENTS_FROM = 'now-24h';
const DEFAULT_LIMIT_PER_TRIGGER = 50;

const NO_TRIGGERS: Trigger[] = [];

export interface UseGroupEventsExplorerParams {
  filter?: MetadataFilters;
  limitPerTrigger?: number;
}

export interface UseGroupEventsExplorerResult {
  triggers: Trigger[];
  events: TriggerEvent[];
  schema: MetadataSchemaResponse;
  isLoading: boolean;
  hasMore: boolean;
  /** Triggers whose events query failed; the rest of the group still renders. */
  failedTriggerIds: string[];
  refetch: () => void;
}

export function useGroupEventsExplorer(
  groupId: string,
  { filter, limitPerTrigger = DEFAULT_LIMIT_PER_TRIGGER }: UseGroupEventsExplorerParams = {},
): UseGroupEventsExplorerResult {
  const getEvents = getTriggerEventsUseCase(eventRepository);
  const getSchema = getMetadataSchemaUseCase(eventRepository);

  const { data: groupTriggers, isLoading: isLoadingTriggers } = useGroupTriggers(groupId);
  const triggers = useMemo(
    () => (groupTriggers ?? NO_TRIGGERS).filter((trigger) => trigger.groupId === groupId),
    [groupTriggers, groupId],
  );

  const filterEntries = filter
    ? Object.entries(filter).filter(
        ([, value]) => value !== undefined && value !== null && value !== '',
      )
    : [];
  const filterJson =
    filterEntries.length > 0 ? JSON.stringify(Object.fromEntries(filterEntries)) : undefined;

  const eventQueries = useQueries({
    queries: triggers.map((trigger) => ({
      queryKey: ['group', groupId, 'events', trigger.id, GROUP_EVENTS_FROM, filterJson, limitPerTrigger],
      queryFn: () =>
        getEvents(trigger.id, {
          from: GROUP_EVENTS_FROM,
          filter: filterJson,
          sort: 'desc' as const,
          limit: limitPerTrigger,
        }),
      enabled: !!groupId,
    })),
  });

  const schemaQueries = useQueries({
    queries: triggers.map((trigger) => ({
      queryKey: [...METADATA_SCHEMA_QUERY_KEY, trigger.id],
      queryFn: () => getSchema(trigger.id),
      staleTime: 5 * 60 * 1000,
    })),
  });

  const events = useMemo(
    () => sortEventsByTimeDesc(eventQueries.flatMap((query) => query.data?.events ?? [])),
    [eventQueries],
  );

  const schema = useMemo<MetadataSchemaResponse>(() => {
    const merged = mergeMetadataSchemas(schemaQueries.map((query) => query.data));
    return {
      triggerId: groupId,
      fields: merged.fields,
      totalEventsAnalyzed: merged.totalEventsAnalyzed,
    };
  }, [schemaQueries, groupId]);

  const failedTriggerIds = triggers
    .filter((_, index) => eventQueries[index]?.isError)
    .map((trigger) => trigger.id);

  return {
    triggers,
    events,
    schema,
    isLoading: isLoadingTriggers || eventQueries.some((query) => query.isLoading),
    hasMore: eventQueries.some((query) => query.data?.hasMore),
    failedTriggerIds,
    refetch: () => {
      void Promise.all(eventQueries.map((query) => query.refetch()));
    },
  };
}
