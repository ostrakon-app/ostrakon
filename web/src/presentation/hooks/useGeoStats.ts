import { useQuery } from '@tanstack/react-query';
import { GeoParams } from '../../domain/entities/Geo';
import type { PaneScopeType } from '../../domain/entities/Pane';
import { groupApi } from '../../infrastructure/api/groupApi';
import { eventRepository } from '../../infrastructure/repositories';
import { getGeoStatsUseCase } from '../../shared/useCases/events';

export const GEO_QUERY_KEY = ['geo'];

/** Geo breakdown of a trigger (`/triggers/:id/geo`) or a group (`/groups/:id/geo`). */
export function useGeoStats(
  scopeType: PaneScopeType,
  scopeId: string | undefined,
  params?: GeoParams,
) {
  const getGeoStats = getGeoStatsUseCase(eventRepository);

  return useQuery({
    queryKey: [...GEO_QUERY_KEY, scopeType, scopeId, params],
    queryFn: () => {
      if (!scopeId) throw new Error('scopeId is required');
      return scopeType === 'group' ? groupApi.getGeo(scopeId, params) : getGeoStats(scopeId, params);
    },
    enabled: !!scopeId,
  });
}
