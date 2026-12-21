import { BreakdownParams, ScopedBreakdown, TriggerEventsParams, TriggerEventsResponse } from '../entities/Event';
import { GeoParams, GeoStats } from '../entities/Geo';
import { PublicPane } from '../entities/Pane';
import { ScopedStats, StatsResponse } from '../entities/Stats';
import {
  PublicTrigger,
  PublicTriggerListResponse,
  PublicTriggerListParams,
  CreateEventRequest,
} from '../entities/Trigger';
import { StatsParams } from './EventRepository';

export interface PublicTriggerRepository {
  getAll(params?: PublicTriggerListParams): Promise<PublicTriggerListResponse>;
  getById(id: string): Promise<PublicTrigger>;
  getStats(id: string, params?: StatsParams): Promise<StatsResponse>;
  getScopedStats(triggerIds: string[], params?: StatsParams): Promise<ScopedStats>;
  getEvents(id: string, params?: TriggerEventsParams): Promise<TriggerEventsResponse>;
  getPanes(id: string): Promise<PublicPane[]>;
  getPaneData(paneId: string, params: Pick<BreakdownParams, 'from' | 'to' | 'tz'>): Promise<ScopedBreakdown>;
  getGeo(id: string, params?: GeoParams): Promise<GeoStats>;
  createEvent(id: string, data?: CreateEventRequest): Promise<void>;
}
