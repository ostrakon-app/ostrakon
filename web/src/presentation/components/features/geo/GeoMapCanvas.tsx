import { geoNaturalEarth1, geoPath } from 'd3-geo';
import type { Feature, Geometry } from 'geojson';
import React, { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { feature } from 'topojson-client';
import type { GeometryCollection, Topology } from 'topojson-specification';
import countriesTopology from 'world-atlas/countries-110m.json';
import type { GeoStats } from '@/domain/entities/Geo';
import { topCountries, unmatchedCount } from '@/domain/models/geoModel';
import { featureAlpha2 } from './countryCodes';

// Loaded lazily through GeoMap: d3-geo, topojson-client and the atlas stay out
// of the main bundle.

const WIDTH = 960;
const HEIGHT = 480;
const MIN_SHADE = 18;
const MAX_SHADE = 88;
const MIN_DOT = 2.5;
const MAX_DOT = 10;

const shade = (count: number, max: number): string => {
  const ratio = max > 0 ? Math.sqrt(count / max) : 0;
  const pct = Math.round(MIN_SHADE + (MAX_SHADE - MIN_SHADE) * ratio);
  return `color-mix(in srgb, var(--color-primary) ${pct}%, var(--color-surface-hover))`;
};

interface CountryShape {
  code: string | null;
  name: string;
  d: string;
}

const createProjection = () => geoNaturalEarth1().fitSize([WIDTH, HEIGHT], { type: 'Sphere' });

const buildShapes = (): CountryShape[] => {
  const topology = countriesTopology as unknown as Topology;
  const collection = feature(topology, topology.objects.countries as GeometryCollection<{ name: string }>);
  const path = geoPath(createProjection());
  return collection.features.flatMap((item: Feature<Geometry, { name: string }>) => {
    const code = featureAlpha2(item.id, item.properties.name);
    // Antarctica never holds a sender and only eats map space.
    if (code === 'AQ') return [];
    const d = path(item);
    return d ? [{ code, name: item.properties.name, d }] : [];
  });
};

interface Hover {
  x: number;
  y: number;
  title: string;
  count: number;
}

interface GeoMapCanvasProps {
  geo: GeoStats;
  className?: string;
}

export const GeoMapCanvas: React.FC<GeoMapCanvasProps> = ({ geo, className }) => {
  const { t, i18n } = useTranslation('triggers');
  const [hover, setHover] = useState<Hover | null>(null);

  const shapes = useMemo(() => buildShapes(), []);
  const projection = useMemo(() => createProjection(), []);

  const regionNames = useMemo(() => {
    try {
      return new Intl.DisplayNames([i18n.language], { type: 'region' });
    } catch {
      return null;
    }
  }, [i18n.language]);
  const countryName = (code: string, fallback: string): string => {
    try {
      return regionNames?.of(code) ?? fallback;
    } catch {
      return fallback;
    }
  };

  // Countries the 110m atlas has no shape for stay counted in an "other" total.
  const knownCodes = useMemo(
    () => new Set(shapes.flatMap((shape) => (shape.code ? [shape.code] : []))),
    [shapes],
  );
  const otherCount = unmatchedCount(geo.countries, knownCodes);
  const listing = topCountries(geo.countries, Number.POSITIVE_INFINITY);

  const maxCountry = Math.max(0, ...Object.values(geo.countries));
  const cities = geo.cities.filter((city) => city.count > 0);
  const maxCity = Math.max(0, ...cities.map((city) => city.count));

  const dots = cities.flatMap((city) => {
    const point = projection([city.lon, city.lat]);
    return point ? [{ city, x: point[0], y: point[1] }] : [];
  });

  const show = (event: React.MouseEvent, title: string, count: number) => {
    const box = event.currentTarget.closest('[data-geo-map]')?.getBoundingClientRect();
    setHover({
      x: event.clientX - (box?.left ?? 0),
      y: event.clientY - (box?.top ?? 0),
      title,
      count,
    });
  };

  return (
    <div data-geo-map className={`relative flex flex-col gap-2 ${className ?? ''}`}>
      <svg
        viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
        role="img"
        aria-label={t('geo.mapLabel')}
        className="h-auto max-h-[300px] w-full"
        onMouseLeave={() => setHover(null)}
      >
        <g>
          {shapes.map((shape) => {
            const code = shape.code;
            const count = code ? (geo.countries[code] ?? 0) : 0;
            return (
              <path
                key={code ?? shape.name}
                d={shape.d}
                data-country={code ?? undefined}
                data-count={count}
                style={{
                  fill: count > 0 ? shade(count, maxCountry) : 'var(--color-surface-hover)',
                }}
                stroke="var(--color-border)"
                strokeWidth={0.5}
                onMouseMove={
                  count > 0 && code
                    ? (event) => show(event, countryName(code, shape.name), count)
                    : undefined
                }
                onMouseLeave={() => setHover(null)}
              />
            );
          })}
        </g>
        <g>
          {dots.map(({ city, x, y }, index) => (
            <circle
              key={`${city.name}-${city.lat}-${city.lon}-${index}`}
              cx={x}
              cy={y}
              r={MIN_DOT + (MAX_DOT - MIN_DOT) * Math.sqrt(city.count / maxCity)}
              data-city={city.name}
              data-count={city.count}
              style={{ fill: 'var(--color-primary)', fillOpacity: 0.55 }}
              stroke="var(--color-primary)"
              strokeWidth={1}
              onMouseMove={(event) => show(event, city.name, city.count)}
              onMouseLeave={() => setHover(null)}
            />
          ))}
        </g>
      </svg>

      <div className="flex items-center gap-2 text-xs text-text-secondary">
        <span>{t('geo.legendLow')}</span>
        <span
          aria-hidden="true"
          className="h-2 w-28 rounded-full border border-border"
          style={{ background: `linear-gradient(to right, ${shade(0, 1)}, ${shade(1, 1)})` }}
        />
        <span>{t('geo.legendHigh')}</span>
        <span className="font-mono">({maxCountry.toLocaleString()})</span>
        {otherCount > 0 && (
          <span className="ml-auto">
            {t('geo.other')}: <span className="font-mono">{otherCount.toLocaleString()}</span>
          </span>
        )}
      </div>

      <table className="sr-only">
        <caption>{t('geo.tableLabel')}</caption>
        <tbody>
          {listing.map(({ code, count }) => (
            <tr key={code}>
              <th scope="row">{countryName(code, code)}</th>
              <td>{count}</td>
            </tr>
          ))}
        </tbody>
      </table>

      {hover && (
        <div
          role="tooltip"
          style={{ left: hover.x + 12, top: hover.y + 12 }}
          className="pointer-events-none absolute z-10 rounded-lg border border-border bg-surface-elevated px-2.5 py-1.5 text-xs text-text-primary"
        >
          <span className="font-semibold">{hover.title}</span>
          <span className="font-mono text-text-secondary">
            : {t('geo.events', { count: hover.count })}
          </span>
        </div>
      )}
    </div>
  );
};
