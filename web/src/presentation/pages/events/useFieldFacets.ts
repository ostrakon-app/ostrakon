import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { EventsScope } from '@/domain/repositories/EventRepository';
import { eventRepository } from '@/infrastructure/repositories';
import { getScopedMetadataFacetsUseCase } from '@/shared/useCases/events';
import { MergedFieldFacets } from './eventsExplorerModel';

export const METADATA_FACETS_QUERY_KEY = 'metadataFacets';

const TOP_LIMIT = 5;
const NO_FACETS: MergedFieldFacets = { totalEvents: 0, present: 0, top: [], min: null, max: null };

export interface UseFieldFacetsParams {
  scope: EventsScope | null;
  field: string;
  /** API `from` value (relative or RFC3339). */
  from: string;
  /** Serialized JSON filter, as sent to the events endpoint. */
  filter?: string;
  /** Fetch only while the field is expanded: collapsed fields cost no request. */
  enabled?: boolean;
  /** False for fields whose top values are not shown (numbers): asks the API to skip them. */
  withTop?: boolean;
}

export interface UseFieldFacetsResult {
  facets: MergedFieldFacets;
  isLoading: boolean;
  /** The request failed, so there is nothing to show for this field. */
  isError: boolean;
  /** The server left triggers out (skipped or over its cap): the counts are lower bounds. */
  isPartial: boolean;
}

/**
 * Server-side facets of one metadata field over a scope: one
 * `GET /events/facets` request, whatever the number of triggers.
 */
export function useFieldFacets({
  scope,
  field,
  from,
  filter,
  enabled = true,
  withTop = true,
}: UseFieldFacetsParams): UseFieldFacetsResult {
  const getFacets = getScopedMetadataFacetsUseCase(eventRepository);
  const limit = withTop ? TOP_LIMIT : 0;

  const query = useQuery({
    queryKey: [METADATA_FACETS_QUERY_KEY, scope, field, from, filter, limit],
    queryFn: () => getFacets(scope as EventsScope, { field, from, filter, limit }),
    staleTime: 30 * 1000,
    retry: false,
    enabled: enabled && scope !== null,
    refetchOnWindowFocus: false,
    placeholderData: keepPreviousData,
  });

  const data = query.data;
  return {
    facets: data
      ? {
          totalEvents: data.totalEvents,
          present: data.present,
          top: data.top.map(({ value, count }) => ({ value, label: String(value), count })),
          min: data.min,
          max: data.max,
        }
      : NO_FACETS,
    isLoading: query.isLoading,
    isError: query.isError,
    isPartial: !!data && (data.skippedTriggerIds.length > 0 || data.truncated),
  };
}
