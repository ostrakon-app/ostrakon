import React, { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import type { GeoParams } from '@/domain/entities/Geo';
import type { PaneScopeType } from '@/domain/entities/Pane';
import { topCountries } from '@/domain/models/geoModel';
import { GeoMap } from '@/presentation/components/features/GeoMap';
import { useGeoStats } from '@/presentation/hooks/useGeoStats';

const TOP_COUNTRIES = 5;

interface GeoStatsMapProps {
  scopeType: PaneScopeType;
  scopeId: string | undefined;
  params: GeoParams;
  /** Adds the top-5 countries list next to the map. */
  withTopCountries?: boolean;
}

/** Loads the geo breakdown of a trigger or group and renders it as a map. */
export const GeoStatsMap: React.FC<GeoStatsMapProps> = ({
  scopeType,
  scopeId,
  params,
  withTopCountries = false,
}) => {
  const { t, i18n } = useTranslation('triggers');
  const { data, isLoading, isError } = useGeoStats(scopeType, scopeId, params);

  const regionNames = useMemo(() => {
    try {
      return new Intl.DisplayNames([i18n.language], { type: 'region' });
    } catch {
      return null;
    }
  }, [i18n.language]);

  if (isLoading) {
    return <p className="py-10 text-center text-sm text-text-muted">{t('geo.loading')}</p>;
  }
  if (isError || !data) {
    return <p className="py-10 text-center text-sm text-text-muted">{t('geo.error')}</p>;
  }

  const top = topCountries(data.countries, TOP_COUNTRIES);
  const nameOf = (code: string): string => {
    try {
      return regionNames?.of(code) ?? code;
    } catch {
      return code;
    }
  };

  return (
    <div
      className={
        withTopCountries && top.length > 0
          ? 'grid grid-cols-1 gap-4 lg:grid-cols-[minmax(0,1fr)_220px]'
          : undefined
      }
    >
      <GeoMap geo={data} />
      {withTopCountries && top.length > 0 && (
        <div className="flex min-w-0 flex-col gap-2">
          <h3 className="text-xs uppercase tracking-widest text-text-muted">
            {t('geo.topCountries')}
          </h3>
          <ol className="flex flex-col gap-1.5">
            {top.map(({ code, count }) => (
              <li key={code} className="flex items-baseline justify-between gap-2 text-sm">
                <span className="truncate text-text-primary">{nameOf(code)}</span>
                <span className="font-mono text-xs tabular-nums text-text-secondary">
                  {count.toLocaleString()}
                </span>
              </li>
            ))}
          </ol>
        </div>
      )}
    </div>
  );
};
