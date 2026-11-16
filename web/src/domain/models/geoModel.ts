import type { GeoStats } from '../entities/Geo';

export interface CountryCount {
  code: string;
  count: number;
}

/** Countries sorted by event count (ties by code), empty buckets dropped. */
export const topCountries = (countries: GeoStats['countries'], limit: number): CountryCount[] =>
  Object.entries(countries)
    .filter(([, count]) => count > 0)
    .map(([code, count]) => ({ code, count }))
    .sort((a, b) => b.count - a.count || a.code.localeCompare(b.code))
    .slice(0, limit);

/** True when the breakdown holds no geolocated event at all. */
export const isGeoEmpty = (geo: GeoStats): boolean =>
  topCountries(geo.countries, 1).length === 0 && !geo.cities.some((city) => city.count > 0);

/** Events in countries missing from the atlas, so they still show up as "other". */
export const unmatchedCount = (
  countries: GeoStats['countries'],
  knownCodes: ReadonlySet<string>,
): number =>
  Object.entries(countries).reduce(
    (sum, [code, count]) => (count > 0 && !knownCodes.has(code) ? sum + count : sum),
    0,
  );
