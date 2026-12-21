import { BreakdownParams, ScopedBreakdown, TriggerEventsParams, TriggerEventsResponse } from '../../domain/entities/Event';
import { GeoParams, GeoStats } from '../../domain/entities/Geo';
import { PublicPane } from '../../domain/entities/Pane';
import { ScopedStats, StatsResponse } from '../../domain/entities/Stats';
import {
  PublicTrigger,
  PublicTriggerListResponse,
  PublicTriggerListParams,
  CreateEventRequest,
} from '../../domain/entities/Trigger';
import { StatsParams } from '../../domain/repositories/EventRepository';
import { PublicTriggerRepository } from '../../domain/repositories/PublicTriggerRepository';
import { publicTriggerApi } from '../api/publicTriggerApi';

const MAX_PUBLIC_STATS_IDS = 50;

export class PublicTriggerRepositoryImpl implements PublicTriggerRepository {
  async getAll(params?: PublicTriggerListParams): Promise<PublicTriggerListResponse> {
    return publicTriggerApi.list(params);
  }

  async getById(id: string): Promise<PublicTrigger> {
    return publicTriggerApi.get(id);
  }

  async getStats(id: string, params?: StatsParams): Promise<StatsResponse> {
    return publicTriggerApi.getStats(id, params);
  }

  /** The API takes 50 ids per call: a list of 50 or fewer is one request, more is one per chunk of 50. */
  async getScopedStats(triggerIds: string[], params?: StatsParams): Promise<ScopedStats> {
    const merged: ScopedStats = { triggers: {}, skippedTriggerIds: [], truncated: false };
    for (let i = 0; i < triggerIds.length; i += MAX_PUBLIC_STATS_IDS) {
      const chunk = await publicTriggerApi.getScopedStats(triggerIds.slice(i, i + MAX_PUBLIC_STATS_IDS), params);
      Object.assign(merged.triggers, chunk.triggers);
      merged.skippedTriggerIds.push(...chunk.skippedTriggerIds);
      merged.truncated = merged.truncated || chunk.truncated;
    }
    return merged;
  }

  async getEvents(id: string, params?: TriggerEventsParams): Promise<TriggerEventsResponse> {
    return publicTriggerApi.getEvents(id, params);
  }

  async getPanes(id: string): Promise<PublicPane[]> {
    return publicTriggerApi.getPanes(id);
  }

  async getPaneData(
    paneId: string,
    params: Pick<BreakdownParams, 'from' | 'to' | 'tz'>,
  ): Promise<ScopedBreakdown> {
    return publicTriggerApi.getPaneData(paneId, params);
  }

  async getGeo(id: string, params?: GeoParams): Promise<GeoStats> {
    return publicTriggerApi.getGeo(id, params);
  }

  async createEvent(id: string, data?: CreateEventRequest): Promise<void> {
    await publicTriggerApi.createEvent(id, data);
  }
}

export const publicTriggerRepository = new PublicTriggerRepositoryImpl();
