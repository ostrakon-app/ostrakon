import React, { Suspense, lazy } from 'react';
import { useTranslation } from 'react-i18next';
import type { GeoStats } from '@/domain/entities/Geo';
import { isGeoEmpty } from '@/domain/models/geoModel';

// d3-geo, topojson-client and the world atlas live in their own chunk, fetched
// only when a map with data is actually rendered.
const GeoMapCanvas = lazy(() =>
  import('./geo/GeoMapCanvas').then((module) => ({ default: module.GeoMapCanvas })),
);

interface GeoMapProps {
  geo: GeoStats;
  className?: string;
}

/** World choropleth by country plus proportional city dots. */
export const GeoMap: React.FC<GeoMapProps> = ({ geo, className }) => {
  const { t } = useTranslation('triggers');

  if (isGeoEmpty(geo)) {
    return <p className="py-10 text-center text-sm text-text-secondary">{t('geo.empty')}</p>;
  }

  return (
    <Suspense
      fallback={<p className="py-10 text-center text-sm text-text-secondary">{t('geo.loading')}</p>}
    >
      <GeoMapCanvas geo={geo} className={className} />
    </Suspense>
  );
};
