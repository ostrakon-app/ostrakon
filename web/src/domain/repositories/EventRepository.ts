import { GeoParams, GeoStats } from '../entities/Geo';
import {
  TriggerEventsResponse,
  TriggerEventsParams,
  MetadataSchemaResponse,
  MetadataFacets,
  MetadataFacetsParams,
} from '../entities/Event';
import { ScopedStats, StatsResponse } from '../entities/Stats';

export interface StatsParams {
  from?: string;
  to?: string;
  interval?: string;
  filter?: string;
}

/** Exactly one selector of the triggers read by `getScopedStats` (`trigger_ids`: 50 max). */
export type StatsScope =
  | { owner: string }
  | { scope: 'all' }
  | { groupId: string }
  | { triggerIds: string[] };

export interface ExportEventsParams {
  from?: string;
  to?: string;
  filter?: string;
}

export interface EventsCsvExport {
  blob: Blob;
  /** Name suggested by the server; `null` when the header is absent. */
  filename: string | null;
}

export interface EventRepository {
  create(triggerId: string, metadata?: Record<string, unknown>): Promise<void>;
  getStats(triggerId: string, params?: StatsParams): Promise<StatsResponse>;
  getScopedStats(scope: StatsScope, params?: StatsParams): Promise<ScopedStats>;
  getEvents(triggerId: string, params?: TriggerEventsParams): Promise<TriggerEventsResponse>;
  getMetadataSchema(triggerId: string): Promise<MetadataSchemaResponse>;
  exportEventsCsv(triggerId: string, params?: ExportEventsParams): Promise<EventsCsvExport>;
  getGeo(triggerId: string, params?: GeoParams): Promise<GeoStats>;
  getMetadataFacets(triggerId: string, params: MetadataFacetsParams): Promise<MetadataFacets>;
}
