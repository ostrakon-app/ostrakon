import React from 'react';
import { useTranslation } from 'react-i18next';
import type { GeoParams } from '@/domain/entities/Geo';
import type { PaneScopeType } from '@/domain/entities/Pane';
import { GeoMap } from '@/presentation/components/features/GeoMap';
import { useGeoStats } from '@/presentation/hooks/useGeoStats';

interface GeoStatsMapProps {
  scopeType: PaneScopeType;
  scopeId: string | undefined;
  params: GeoParams;
}

// A trigger or group that is gone (or no longer readable) answers 404/403: that is
// an empty map, not a failure to report.
const isScopeGone = (error: unknown): boolean => {
  const status = (error as { status?: number } | null)?.status;
  return status === 403 || status === 404;
};

/** Loads the geo breakdown of a trigger or group and renders it as a map. */
export const GeoStatsMap: React.FC<GeoStatsMapProps> = ({ scopeType, scopeId, params }) => {
  const { t } = useTranslation('triggers');
  const { data, error, isLoading, isError } = useGeoStats(scopeType, scopeId, params);

  if (isLoading) {
    return <p className="py-10 text-center text-sm text-text-secondary">{t('geo.loading')}</p>;
  }
  if (isError && isScopeGone(error)) {
    return <p className="py-10 text-center text-sm text-text-secondary">{t('geo.empty')}</p>;
  }
  if (isError || !data) {
    return <p className="py-10 text-center text-sm text-text-secondary">{t('geo.error')}</p>;
  }

  return <GeoMap geo={data} />;
};
