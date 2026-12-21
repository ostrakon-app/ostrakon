import {
  BreakdownParams,
  ScopedBreakdown,
  TriggerEventsResponse,
  TriggerEventsParams,
  TriggerEvent,
  EventMetadata,
  MetadataSchemaResponse,
  MetadataFieldType,
  MetadataFieldStats,
  MetadataFacets,
  MetadataFacetsParams,
  ScopedEventsResponse,
  ScopedMetadataFacets,
  ScopedMetadataSchema,
} from '../../domain/entities/Event';
import { GeoParams, GeoStats } from '../../domain/entities/Geo';
import { StatsResponse, BucketResponse, ScopedStats } from '../../domain/entities/Stats';
import {
  EventsCsvExport,
  EventsScope,
  ExportEventsParams,
  StatsParams,
  StatsScope,
} from '../../domain/repositories/EventRepository';
import { httpClient } from './httpClient';

// API response type (snake_case from backend)
interface APIStatsResponse {
  trigger_id: string;
  total: number;
  from: string;
  to: string;
  buckets: Array<{
    time: string;
    count: number;
  }>;
}

// Mapper
const mapStatsResponse = (api: APIStatsResponse): StatsResponse => ({
  triggerId: api.trigger_id,
  total: api.total,
  from: api.from,
  to: api.to,
  buckets: api.buckets.map((b): BucketResponse => ({
    time: b.time,
    count: b.count,
  })),
});

// API response of GET /stats and GET /public/stats
export interface APIScopedStatsResponse {
  triggers: Record<string, { buckets: Array<{ time: string; count: number }> | null }>;
  skipped_trigger_ids: string[] | null;
  truncated: boolean;
}

export const mapScopedStatsResponse = (api: APIScopedStatsResponse): ScopedStats => ({
  triggers: Object.fromEntries(
    Object.entries(api.triggers ?? {}).map(([id, entry]) => [
      id,
      (entry.buckets ?? []).map((b): BucketResponse => ({ time: b.time, count: b.count })),
    ]),
  ),
  skippedTriggerIds: api.skipped_trigger_ids ?? [],
  truncated: api.truncated ?? false,
});

export const statsQueryParams = (params?: StatsParams): URLSearchParams => {
  const queryParams = new URLSearchParams();
  if (params?.from) queryParams.append('from', params.from);
  if (params?.to) queryParams.append('to', params.to);
  if (params?.interval) queryParams.append('interval', params.interval);
  if (params?.filter) queryParams.append('filter', params.filter);
  return queryParams;
};

export interface BatchEventResponse {
  accepted: number;
  total: number;
}

// API response types for events list (snake_case from backend)
interface APITriggerEventResponse {
  time: string;
  trigger_id: string;
  metadata: Record<string, unknown>;
}

interface APITriggerEventsResponse {
  trigger_id: string;
  events: APITriggerEventResponse[];
  next_cursor: string | null;
  has_more: boolean;
}

// Mapper for events response
const mapEventsResponse = (api: APITriggerEventsResponse): TriggerEventsResponse => ({
  triggerId: api.trigger_id,
  events: api.events.map((e): TriggerEvent => ({
    time: e.time,
    triggerId: e.trigger_id,
    metadata: e.metadata as EventMetadata,
  })),
  nextCursor: api.next_cursor,
  hasMore: api.has_more,
});

// API response of GET /events
interface APIScopedEventsResponse {
  events: APITriggerEventResponse[];
  next_cursor?: string | null;
  has_more: boolean;
  skipped_trigger_ids: string[] | null;
  truncated: boolean;
}

const mapScopedEventsResponse = (api: APIScopedEventsResponse): ScopedEventsResponse => ({
  events: (api.events ?? []).map((e): TriggerEvent => ({
    time: e.time,
    triggerId: e.trigger_id,
    metadata: e.metadata as EventMetadata,
  })),
  nextCursor: api.next_cursor ?? null,
  hasMore: api.has_more,
  skippedTriggerIds: api.skipped_trigger_ids ?? [],
  truncated: api.truncated ?? false,
});

// field_stats of GET /events/schema and GET /triggers/:id/metadata
type APIFieldStats = Record<string, { present: number; distinct: number; distinct_capped: boolean }>;

const mapFieldStats = (api: APIFieldStats | null | undefined): Record<string, MetadataFieldStats> =>
  Object.fromEntries(
    Object.entries(api ?? {}).map(([key, s]) => [
      key,
      { present: s.present, distinct: s.distinct, distinctCapped: s.distinct_capped },
    ])
  );

// API response of GET /events/schema
interface APIScopedSchemaResponse {
  fields: Record<string, string> | null;
  field_stats?: APIFieldStats | null;
  total_events_analyzed: number;
  skipped_trigger_ids: string[] | null;
  truncated: boolean;
}

const mapScopedSchemaResponse = (api: APIScopedSchemaResponse): ScopedMetadataSchema => ({
  fields: (api.fields ?? {}) as Record<string, MetadataFieldType>,
  stats: mapFieldStats(api.field_stats),
  totalEventsAnalyzed: api.total_events_analyzed,
  skippedTriggerIds: api.skipped_trigger_ids ?? [],
  truncated: api.truncated ?? false,
});

// API response of GET /events/facets
interface APIScopedFacetsResponse {
  field: string;
  total_events: number;
  present: number;
  top: Array<{ value: string | number | boolean; count: number }> | null;
  min?: number;
  max?: number;
  skipped_trigger_ids: string[] | null;
  truncated: boolean;
}

const mapScopedFacetsResponse = (api: APIScopedFacetsResponse): ScopedMetadataFacets => ({
  field: api.field,
  totalEvents: api.total_events,
  present: api.present,
  top: api.top ?? [],
  min: api.min ?? null,
  max: api.max ?? null,
  skippedTriggerIds: api.skipped_trigger_ids ?? [],
  truncated: api.truncated ?? false,
});

// API response of GET /events/breakdown
export interface APIScopedBreakdownResponse {
  dimension: string;
  cross?: string;
  measure?: string;
  total: number;
  total_value?: number;
  buckets: Array<{ key: string; count: number; value?: number }> | null;
  pairs: Array<{ key: string; cross_key: string | null; count: number; value?: number }> | null;
  skipped_trigger_ids: string[] | null;
  truncated: boolean;
}

export const mapScopedBreakdownResponse = (api: APIScopedBreakdownResponse): ScopedBreakdown => ({
  dimension: api.dimension,
  cross: api.cross ?? null,
  measure: api.measure ?? 'count',
  total: api.total,
  ...(api.total_value !== undefined ? { totalValue: api.total_value } : {}),
  buckets: (api.buckets ?? []).map((b) => ({
    key: b.key,
    count: b.count,
    ...(b.value !== undefined ? { value: b.value } : {}),
  })),
  pairs: (api.pairs ?? []).map((p) => ({
    key: p.key,
    crossKey: p.cross_key,
    count: p.count,
    ...(p.value !== undefined ? { value: p.value } : {}),
  })),
  skippedTriggerIds: api.skipped_trigger_ids ?? [],
  truncated: api.truncated ?? false,
});

// Exactly one scope selector, shared by the scoped events, schema, facets, breakdown and stats endpoints.
const scopeQueryParams = (scope: EventsScope): URLSearchParams => {
  const queryParams = new URLSearchParams();
  if ('owner' in scope) queryParams.append('owner', scope.owner);
  else if ('scope' in scope) queryParams.append('scope', scope.scope);
  else if ('groupId' in scope) queryParams.append('group_id', scope.groupId);
  else queryParams.append('trigger_ids', scope.triggerIds.join(','));
  return queryParams;
};

// API response type for metadata schema
interface APIMetadataSchemaResponse {
  trigger_id: string;
  fields: Record<string, string>;
  field_stats?: APIFieldStats | null;
  total_events_analyzed: number;
}

// Mapper for metadata schema response
const mapMetadataSchemaResponse = (api: APIMetadataSchemaResponse): MetadataSchemaResponse => ({
  triggerId: api.trigger_id,
  fields: api.fields as Record<string, MetadataFieldType>,
  stats: mapFieldStats(api.field_stats),
  totalEventsAnalyzed: api.total_events_analyzed,
});

// API response type shared by the trigger and group geo endpoints
export interface APIGeoResponse {
  countries: Record<string, number>;
  cities: Array<{ name: string; lat: number; lon: number; count: number }>;
}

export const mapGeoResponse = (api: APIGeoResponse): GeoStats => ({
  countries: api.countries ?? {},
  cities: (api.cities ?? []).map((c) => ({ name: c.name, lat: c.lat, lon: c.lon, count: c.count })),
});

export const geoQueryString = (params?: GeoParams): string => {
  const queryParams = new URLSearchParams();
  if (params?.from) queryParams.append('from', params.from);
  if (params?.to) queryParams.append('to', params.to);
  if (params?.filter) queryParams.append('filter', params.filter);
  return queryParams.toString() ? `?${queryParams.toString()}` : '';
};

// API response type for metadata facets
interface APIMetadataFacetsResponse {
  trigger_id: string;
  field: string;
  total_events: number;
  present: number;
  top: Array<{ value: string | number | boolean; count: number }>;
  min?: number;
  max?: number;
}

const mapMetadataFacetsResponse = (api: APIMetadataFacetsResponse): MetadataFacets => ({
  triggerId: api.trigger_id,
  field: api.field,
  totalEvents: api.total_events,
  present: api.present,
  top: api.top,
  min: api.min ?? null,
  max: api.max ?? null,
});

export const eventApi = {
  create: async (triggerId: string, metadata?: Record<string, unknown>): Promise<void> => {
    await httpClient.post(`/triggers/${triggerId}/events`, { metadata });
  },

  createBatch: async (
    triggerId: string,
    events: Array<{ metadata?: Record<string, unknown> }>
  ): Promise<BatchEventResponse> => {
    return httpClient.post<BatchEventResponse>(`/triggers/${triggerId}/events/batch`, { events });
  },

  getStats: async (triggerId: string, params?: StatsParams): Promise<StatsResponse> => {
    const queryParams = new URLSearchParams();
    if (params?.from) queryParams.append('from', params.from);
    if (params?.to) queryParams.append('to', params.to);
    if (params?.interval) queryParams.append('interval', params.interval);
    if (params?.filter) queryParams.append('filter', params.filter);

    const query = queryParams.toString() ? `?${queryParams.toString()}` : '';
    const response = await httpClient.get<APIStatsResponse>(`/triggers/${triggerId}/stats${query}`);
    return mapStatsResponse(response);
  },

  // One call for the sparklines of a whole list: exactly one scope selector, by=trigger.
  getScopedStats: async (scope: StatsScope, params?: StatsParams): Promise<ScopedStats> => {
    const queryParams = scopeQueryParams(scope);
    queryParams.append('by', 'trigger');
    statsQueryParams(params).forEach((value, key) => queryParams.append(key, value));

    const response = await httpClient.get<APIScopedStatsResponse>(`/stats?${queryParams.toString()}`);
    return mapScopedStatsResponse(response);
  },

  getEvents: async (triggerId: string, params?: TriggerEventsParams): Promise<TriggerEventsResponse> => {
    const queryParams = new URLSearchParams();
    if (params?.from) queryParams.append('from', params.from);
    if (params?.to) queryParams.append('to', params.to);
    if (params?.filter) queryParams.append('filter', params.filter);
    if (params?.sort) queryParams.append('sort', params.sort);
    if (params?.limit) queryParams.append('limit', params.limit.toString());
    if (params?.cursor) queryParams.append('cursor', params.cursor);

    const query = queryParams.toString() ? `?${queryParams.toString()}` : '';
    const response = await httpClient.get<APITriggerEventsResponse>(`/triggers/${triggerId}/events${query}`);
    return mapEventsResponse(response);
  },

  // One global page of a whole scope: the server merges the triggers in (time, id) order.
  getScopedEvents: async (scope: EventsScope, params?: TriggerEventsParams): Promise<ScopedEventsResponse> => {
    const queryParams = scopeQueryParams(scope);
    if (params?.from) queryParams.append('from', params.from);
    if (params?.to) queryParams.append('to', params.to);
    if (params?.filter) queryParams.append('filter', params.filter);
    if (params?.sort) queryParams.append('sort', params.sort);
    if (params?.limit) queryParams.append('limit', params.limit.toString());
    if (params?.cursor) queryParams.append('cursor', params.cursor);

    const response = await httpClient.get<APIScopedEventsResponse>(`/events?${queryParams.toString()}`);
    return mapScopedEventsResponse(response);
  },

  getScopedMetadataSchema: async (scope: EventsScope): Promise<ScopedMetadataSchema> => {
    const response = await httpClient.get<APIScopedSchemaResponse>(
      `/events/schema?${scopeQueryParams(scope).toString()}`
    );
    return mapScopedSchemaResponse(response);
  },

  getScopedMetadataFacets: async (scope: EventsScope, params: MetadataFacetsParams): Promise<ScopedMetadataFacets> => {
    const queryParams = scopeQueryParams(scope);
    queryParams.append('field', params.field);
    if (params.from) queryParams.append('from', params.from);
    if (params.to) queryParams.append('to', params.to);
    if (params.filter) queryParams.append('filter', params.filter);
    if (params.limit !== undefined) queryParams.append('limit', params.limit.toString());

    const response = await httpClient.get<APIScopedFacetsResponse>(`/events/facets?${queryParams.toString()}`);
    return mapScopedFacetsResponse(response);
  },

  getScopedBreakdown: async (scope: EventsScope, params: BreakdownParams): Promise<ScopedBreakdown> => {
    const queryParams = scopeQueryParams(scope);
    queryParams.append('dimension', params.dimension);
    if (params.cross) queryParams.append('cross', params.cross);
    if (params.tz) queryParams.append('tz', params.tz);
    if (params.measure) queryParams.append('measure', params.measure);
    if (params.from) queryParams.append('from', params.from);
    if (params.to) queryParams.append('to', params.to);
    if (params.filter) queryParams.append('filter', params.filter);
    if (params.limit !== undefined) queryParams.append('limit', params.limit.toString());

    const response = await httpClient.get<APIScopedBreakdownResponse>(`/events/breakdown?${queryParams.toString()}`);
    return mapScopedBreakdownResponse(response);
  },

  exportEventsCsv: async (triggerId: string, params?: ExportEventsParams): Promise<EventsCsvExport> => {
    const queryParams = new URLSearchParams();
    if (params?.from) queryParams.append('from', params.from);
    if (params?.to) queryParams.append('to', params.to);
    if (params?.filter) queryParams.append('filter', params.filter);

    const query = queryParams.toString() ? `?${queryParams.toString()}` : '';
    return httpClient.getBlob(`/triggers/${triggerId}/events/export${query}`);
  },

  getMetadataSchema: async (triggerId: string): Promise<MetadataSchemaResponse> => {
    const response = await httpClient.get<APIMetadataSchemaResponse>(`/triggers/${triggerId}/metadata`);
    return mapMetadataSchemaResponse(response);
  },

  getGeo: async (triggerId: string, params?: GeoParams): Promise<GeoStats> => {
    const response = await httpClient.get<APIGeoResponse>(`/triggers/${triggerId}/geo${geoQueryString(params)}`);
    return mapGeoResponse(response);
  },

  getMetadataFacets: async (triggerId: string, params: MetadataFacetsParams): Promise<MetadataFacets> => {
    const queryParams = new URLSearchParams({ field: params.field });
    if (params.from) queryParams.append('from', params.from);
    if (params.to) queryParams.append('to', params.to);
    if (params.filter) queryParams.append('filter', params.filter);
    if (params.limit !== undefined) queryParams.append('limit', params.limit.toString());

    const response = await httpClient.get<APIMetadataFacetsResponse>(
      `/triggers/${triggerId}/metadata/facets?${queryParams.toString()}`
    );
    return mapMetadataFacetsResponse(response);
  },
};
