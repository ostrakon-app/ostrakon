import {
  BreakdownParams,
  ScopedBreakdown,
  TriggerEventsResponse,
  TriggerEventsParams,
  TriggerEvent,
  EventMetadata,
  MetadataSchemaResponse,
  MetadataFieldType,
} from '../../domain/entities/Event';
import { GeoParams, GeoStats } from '../../domain/entities/Geo';
import { PublicPane } from '../../domain/entities/Pane';
import { StatsResponse, BucketResponse, ScopedStats } from '../../domain/entities/Stats';
import {
  PublicTrigger,
  PublicTriggerListResponse,
  PublicTriggerListParams,
  CreateEventRequest,
} from '../../domain/entities/Trigger';
import { StatsParams } from '../../domain/repositories/EventRepository';
import {
  APIGeoResponse,
  APIScopedBreakdownResponse,
  APIScopedStatsResponse,
  geoQueryString,
  mapGeoResponse,
  mapScopedBreakdownResponse,
  mapScopedStatsResponse,
  statsQueryParams,
} from './eventApi';
import { httpClient } from './httpClient';
import { APIPublicPaneResponse, mapApiPublicPaneToDomain } from './paneApi';

// API response types (snake_case from backend)
interface APIPublicTriggerResponse {
  id: string;
  name: string;
  color: string | null;
  description?: string;
  tags: string[];
  owner: string;
  owner_type: 'account' | 'tenant' | 'system';
  allow_public_events: boolean;
  event_mode: 'click' | 'batch' | 'both';
  max_batch_size: number | null;
  total_events: number;
}

interface APIPublicTriggerListResponse {
  triggers: APIPublicTriggerResponse[];
  total: number;
  limit: number;
  offset: number;
}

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

interface APIMetadataSchemaResponse {
  trigger_id: string;
  fields: Record<string, string>;
  total_events_analyzed: number;
}

// Mappers
const mapApiPublicTriggerToDomain = (api: APIPublicTriggerResponse): PublicTrigger => ({
  id: api.id,
  name: api.name,
  color: api.color ?? null,
  description: api.description,
  tags: api.tags ?? [],
  owner: api.owner,
  ownerType: api.owner_type,
  allowPublicEvents: api.allow_public_events,
  eventMode: api.event_mode ?? 'both',
  maxBatchSize: api.max_batch_size ?? null,
  totalEvents: api.total_events ?? 0,
});

const mapApiPublicTriggerListToDomain = (api: APIPublicTriggerListResponse): PublicTriggerListResponse => ({
  triggers: api.triggers.map(mapApiPublicTriggerToDomain),
  total: api.total,
  limit: api.limit,
  offset: api.offset,
});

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

const mapMetadataSchemaResponse = (api: APIMetadataSchemaResponse): MetadataSchemaResponse => ({
  triggerId: api.trigger_id,
  fields: api.fields as Record<string, MetadataFieldType>,
  totalEventsAnalyzed: api.total_events_analyzed,
});

export const publicTriggerApi = {
  list: async (params?: PublicTriggerListParams): Promise<PublicTriggerListResponse> => {
    const queryParams = new URLSearchParams();
    if (params?.limit !== undefined) queryParams.append('limit', params.limit.toString());
    if (params?.offset !== undefined) queryParams.append('offset', params.offset.toString());
    if (params?.tags) queryParams.append('tags', params.tags);
    if (params?.allowPublicEvents !== undefined) queryParams.append('allow_public_events', params.allowPublicEvents.toString());
    if (params?.search) queryParams.append('search', params.search);

    const query = queryParams.toString() ? `?${queryParams.toString()}` : '';
    const response = await httpClient.get<APIPublicTriggerListResponse>(`/public/triggers${query}`, true);
    return mapApiPublicTriggerListToDomain(response);
  },

  get: async (id: string): Promise<PublicTrigger> => {
    const response = await httpClient.get<APIPublicTriggerResponse>(`/public/triggers/${id}`, true);
    return mapApiPublicTriggerToDomain(response);
  },

  getStats: async (id: string, params?: StatsParams): Promise<StatsResponse> => {
    const queryParams = new URLSearchParams();
    if (params?.from) queryParams.append('from', params.from);
    if (params?.to) queryParams.append('to', params.to);
    if (params?.interval) queryParams.append('interval', params.interval);
    if (params?.filter) queryParams.append('filter', params.filter);

    const query = queryParams.toString() ? `?${queryParams.toString()}` : '';
    const response = await httpClient.get<APIStatsResponse>(`/public/triggers/${id}/stats${query}`, true);
    return mapStatsResponse(response);
  },

  // Sparklines of several public triggers in one call (50 ids max per call).
  getScopedStats: async (triggerIds: string[], params?: StatsParams): Promise<ScopedStats> => {
    const queryParams = new URLSearchParams({ trigger_ids: triggerIds.join(',') });
    statsQueryParams(params).forEach((value, key) => queryParams.append(key, value));

    const response = await httpClient.get<APIScopedStatsResponse>(`/public/stats?${queryParams.toString()}`, true);
    return mapScopedStatsResponse(response);
  },

  // Public panes of a public trigger, in display order.
  getPanes: async (id: string): Promise<PublicPane[]> => {
    const response = await httpClient.get<APIPublicPaneResponse[]>(`/public/triggers/${id}/panes`, true);
    return response.map(mapApiPublicPaneToDomain);
  },

  // The figures of a public pane: the API reads its stored config, the caller only
  // picks the window and the time zone of the hour and weekday axes.
  getPaneData: async (
    paneId: string,
    params: Pick<BreakdownParams, 'from' | 'to' | 'tz'>,
  ): Promise<ScopedBreakdown> => {
    const queryParams = new URLSearchParams();
    if (params.from) queryParams.append('from', params.from);
    if (params.to) queryParams.append('to', params.to);
    if (params.tz) queryParams.append('tz', params.tz);

    const query = queryParams.toString() ? `?${queryParams.toString()}` : '';
    const response = await httpClient.get<APIScopedBreakdownResponse>(`/public/panes/${paneId}/data${query}`, true);
    return mapScopedBreakdownResponse(response);
  },

  getGeo: async (id: string, params?: GeoParams): Promise<GeoStats> => {
    const response = await httpClient.get<APIGeoResponse>(`/public/triggers/${id}/geo${geoQueryString(params)}`, true);
    return mapGeoResponse(response);
  },

  createEvent: async (id: string, data?: CreateEventRequest): Promise<void> => {
    await httpClient.post(`/public/triggers/${id}/events`, data || {}, true);
  },

  getEvents: async (id: string, params?: TriggerEventsParams): Promise<TriggerEventsResponse> => {
    const queryParams = new URLSearchParams();
    if (params?.from) queryParams.append('from', params.from);
    if (params?.to) queryParams.append('to', params.to);
    if (params?.filter) queryParams.append('filter', params.filter);
    if (params?.sort) queryParams.append('sort', params.sort);
    if (params?.limit) queryParams.append('limit', params.limit.toString());
    if (params?.cursor) queryParams.append('cursor', params.cursor);

    const query = queryParams.toString() ? `?${queryParams.toString()}` : '';
    const response = await httpClient.get<APITriggerEventsResponse>(`/public/triggers/${id}/events${query}`, true);
    return mapEventsResponse(response);
  },

  getMetadataSchema: async (id: string): Promise<MetadataSchemaResponse> => {
    const response = await httpClient.get<APIMetadataSchemaResponse>(`/public/triggers/${id}/metadata`, true);
    return mapMetadataSchemaResponse(response);
  },
};
