// Geo aggregation entities - mirror the trigger and group geo endpoints.

export interface GeoCity {
  name: string;
  lat: number;
  lon: number;
  count: number;
}

export interface GeoStats {
  /** Event count per ISO 3166-1 alpha-2 country code. */
  countries: Record<string, number>;
  cities: GeoCity[];
}

export interface GeoParams {
  from?: string;
  to?: string;
  filter?: string;
}
