import {
  BreakdownParams,
  ScopedBreakdown,
  TriggerEventsResponse,
  TriggerEventsParams,
  MetadataSchemaResponse,
  MetadataFacets,
  MetadataFacetsParams,
  ScopedEventsResponse,
  ScopedMetadataFacets,
  ScopedMetadataSchema,
} from '../../domain/entities/Event';
import { GeoParams, GeoStats } from '../../domain/entities/Geo';
import { ScopedStats, StatsResponse } from '../../domain/entities/Stats';
import {
  EventRepository,
  EventsCsvExport,
  EventsScope,
  ExportEventsParams,
  StatsParams,
  StatsScope,
} from '../../domain/repositories/EventRepository';
import { eventApi } from '../api/eventApi';

export class EventRepositoryImpl implements EventRepository {
  async create(triggerId: string, metadata?: Record<string, unknown>): Promise<void> {
    await eventApi.create(triggerId, metadata);
  }

  async getStats(triggerId: string, params?: StatsParams): Promise<StatsResponse> {
    return eventApi.getStats(triggerId, params);
  }

  async getScopedStats(scope: StatsScope, params?: StatsParams): Promise<ScopedStats> {
    return eventApi.getScopedStats(scope, params);
  }

  async getEvents(triggerId: string, params?: TriggerEventsParams): Promise<TriggerEventsResponse> {
    return eventApi.getEvents(triggerId, params);
  }

  async exportEventsCsv(triggerId: string, params?: ExportEventsParams): Promise<EventsCsvExport> {
    return eventApi.exportEventsCsv(triggerId, params);
  }

  async getScopedEvents(scope: EventsScope, params?: TriggerEventsParams): Promise<ScopedEventsResponse> {
    return eventApi.getScopedEvents(scope, params);
  }

  async getScopedMetadataSchema(scope: EventsScope): Promise<ScopedMetadataSchema> {
    return eventApi.getScopedMetadataSchema(scope);
  }

  async getScopedMetadataFacets(
    scope: EventsScope,
    params: MetadataFacetsParams,
  ): Promise<ScopedMetadataFacets> {
    return eventApi.getScopedMetadataFacets(scope, params);
  }

  async getScopedBreakdown(scope: EventsScope, params: BreakdownParams): Promise<ScopedBreakdown> {
    return eventApi.getScopedBreakdown(scope, params);
  }

  async getMetadataSchema(triggerId: string): Promise<MetadataSchemaResponse> {
    return eventApi.getMetadataSchema(triggerId);
  }

  async getGeo(triggerId: string, params?: GeoParams): Promise<GeoStats> {
    return eventApi.getGeo(triggerId, params);
  }

  async getMetadataFacets(triggerId: string, params: MetadataFacetsParams): Promise<MetadataFacets> {
    return eventApi.getMetadataFacets(triggerId, params);
  }
}

export const eventRepository = new EventRepositoryImpl();
