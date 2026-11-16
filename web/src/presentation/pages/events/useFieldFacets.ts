import { keepPreviousData, useQueries } from '@tanstack/react-query';
import { eventRepository } from '@/infrastructure/repositories';
import { getMetadataFacetsUseCase } from '@/shared/useCases/events';
import { mergeMetadataFacets, MergedFieldFacets } from './eventsExplorerModel';

export const METADATA_FACETS_QUERY_KEY = 'metadataFacets';

const TOP_LIMIT = 5;
// With several triggers each one returns more values than shown so the merged
// top-N is closer to the true one.
const MULTI_TRIGGER_FETCH_LIMIT = 20;

export interface UseFieldFacetsParams {
  triggerIds: string[];
  field: string;
  /** API `from` value (relative or RFC3339). */
  from: string;
  /** Serialized JSON filter, as sent to the events endpoint. */
  filter?: string;
}

export interface UseFieldFacetsResult {
  facets: MergedFieldFacets;
  isLoading: boolean;
  /** Every trigger query failed, so there is nothing to show for this field. */
  isError: boolean;
}

/**
 * Server-side facets of one metadata field.
 *
 * The facets endpoint is trigger-scoped: one query per trigger in scope, summed
 * client-side (see `mergeMetadataFacets`). A trigger that fails (e.g. a `_geo_*`
 * key its schema does not expose) is left out of the sum instead of blanking
 * the field.
 */
export function useFieldFacets({
  triggerIds,
  field,
  from,
  filter,
}: UseFieldFacetsParams): UseFieldFacetsResult {
  const getFacets = getMetadataFacetsUseCase(eventRepository);
  const limit = triggerIds.length > 1 ? MULTI_TRIGGER_FETCH_LIMIT : TOP_LIMIT;

  const queries = useQueries({
    queries: triggerIds.map((triggerId) => ({
      queryKey: [METADATA_FACETS_QUERY_KEY, triggerId, field, from, filter, limit],
      queryFn: () => getFacets(triggerId, { field, from, filter, limit }),
      staleTime: 30 * 1000,
      retry: false,
      placeholderData: keepPreviousData,
    })),
  });

  return {
    facets: mergeMetadataFacets(
      queries.map((query) => query.data),
      TOP_LIMIT,
    ),
    isLoading: queries.some((query) => query.isLoading),
    isError: queries.length > 0 && queries.every((query) => query.isError),
  };
}
