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

/** Loads the geo breakdown of a trigger or group and renders it as a map. */
export const GeoStatsMap: React.FC<GeoStatsMapProps> = ({ scopeType, scopeId, params }) => {
  const { t } = useTranslation('triggers');
  const { data, isLoading, isError } = useGeoStats(scopeType, scopeId, params);

  if (isLoading) {
    return <p className="py-10 text-center text-sm text-text-muted">{t('geo.loading')}</p>;
  }
  if (isError || !data) {
    return <p className="py-10 text-center text-sm text-text-muted">{t('geo.error')}</p>;
  }

  return <GeoMap geo={data} />;
};
