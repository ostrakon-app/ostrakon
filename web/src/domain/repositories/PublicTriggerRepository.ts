import { StatsResponse } from '../entities/Stats';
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
  createEvent(id: string, data?: CreateEventRequest): Promise<void>;
}
