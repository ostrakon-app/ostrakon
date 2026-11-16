import { TriggerEventsResponse, TriggerEventsParams, MetadataSchemaResponse } from '../entities/Event';
import { GeoParams, GeoStats } from '../entities/Geo';
import { StatsResponse } from '../entities/Stats';

export interface StatsParams {
  from?: string;
  to?: string;
  interval?: string;
  filter?: string;
}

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
  getEvents(triggerId: string, params?: TriggerEventsParams): Promise<TriggerEventsResponse>;
  getMetadataSchema(triggerId: string): Promise<MetadataSchemaResponse>;
  exportEventsCsv(triggerId: string, params?: ExportEventsParams): Promise<EventsCsvExport>;
  getGeo(triggerId: string, params?: GeoParams): Promise<GeoStats>;
}
