import { TriggerEventsParams, TriggerEventsResponse } from '../../domain/entities/Event';
import { StatsResponse } from '../../domain/entities/Stats';
import {
  PublicTrigger,
  PublicTriggerListResponse,
  PublicTriggerListParams,
  CreateEventRequest,
} from '../../domain/entities/Trigger';
import { StatsParams } from '../../domain/repositories/EventRepository';
import { PublicTriggerRepository } from '../../domain/repositories/PublicTriggerRepository';
import { publicTriggerApi } from '../api/publicTriggerApi';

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

  async getEvents(id: string, params?: TriggerEventsParams): Promise<TriggerEventsResponse> {
    return publicTriggerApi.getEvents(id, params);
  }

  async createEvent(id: string, data?: CreateEventRequest): Promise<void> {
    await publicTriggerApi.createEvent(id, data);
  }
}

export const publicTriggerRepository = new PublicTriggerRepositoryImpl();
