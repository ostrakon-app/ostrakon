import React, { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import type { PaneScopeType } from '@/domain/entities/Pane';
import { GeoStatsMap } from '@/presentation/components/features/GeoStatsMap';
import type { ChartControlsState } from '@/presentation/hooks/useChartControls';

interface GeoCardProps {
  scopeType: PaneScopeType;
  scopeId: string;
  controls: ChartControlsState;
}

/** "Locations" card of the trigger and group overviews, following the chart range. */
export const GeoCard: React.FC<GeoCardProps> = ({ scopeType, scopeId, controls }) => {
  const { t } = useTranslation('triggers');
  const { from, to } = controls.queryParams;
  const params = useMemo(() => ({ from, to }), [from, to]);

  return (
    <section className="flex flex-col gap-3 rounded-lg border border-border bg-surface p-4">
      <h2 className="text-sm font-semibold text-text-primary">{t('geo.title')}</h2>
      <GeoStatsMap scopeType={scopeType} scopeId={scopeId} params={params} withTopCountries />
    </section>
  );
};
