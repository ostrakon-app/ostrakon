import { TriggerEventsResponse, TriggerEventsParams, MetadataSchemaResponse } from '../entities/Event';
import { StatsResponse } from '../entities/Stats';

export interface StatsParams {
  from?: string;
  to?: string;
  interval?: string;
  filter?: string;
}

export interface EventRepository {
  create(triggerId: string, metadata?: Record<string, unknown>): Promise<void>;
  getStats(triggerId: string, params?: StatsParams): Promise<StatsResponse>;
  getEvents(triggerId: string, params?: TriggerEventsParams): Promise<TriggerEventsResponse>;
  getMetadataSchema(triggerId: string): Promise<MetadataSchemaResponse>;
}
