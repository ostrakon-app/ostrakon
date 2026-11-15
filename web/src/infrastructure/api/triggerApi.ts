import { TransferTriggerRequest } from '../../domain/entities/Tenant';
import {
  Trigger,
  CreateTriggerRequest,
  UpdateTriggerRequest,
} from '../../domain/entities/Trigger';
import { httpClient } from './httpClient';

// API response type (snake_case from backend)
export interface APITriggerResponse {
  id: string;
  name: string;
  slug: string | null;
  color: string | null;
  description?: string;
  tags: string[];
  account_id: string;
  created_at: string;
  allow_public_events: boolean;
  event_mode: 'click' | 'batch' | 'both';
  max_batch_size: number | null;
  total_events: number;
  group_id: string | null;
  public_quota?: {
    hourly_limit?: number;
    daily_limit?: number;
    current_hourly?: number;
    current_daily?: number;
  };
}

// Mapper
export const mapApiTriggerToDomain = (api: APITriggerResponse): Trigger => ({
  id: api.id,
  name: api.name,
  slug: api.slug ?? null,
  color: api.color ?? null,
  description: api.description,
  tags: api.tags || [],
  accountId: api.account_id,
  createdAt: api.created_at,
  allowPublicEvents: api.allow_public_events ?? false,
  eventMode: api.event_mode ?? 'both',
  maxBatchSize: api.max_batch_size ?? null,
  totalEvents: api.total_events ?? 0,
  groupId: api.group_id ?? null,
  publicQuota: api.public_quota ?? undefined,
});

// API request type (snake_case for backend)
interface APICreateTriggerRequest {
  name: string;
  color: string;
  description?: string;
  tags?: string[];
  allow_public_events?: boolean;
  public_quota?: {
    hourly_limit?: number;
    daily_limit?: number;
  };
  event_mode?: 'click' | 'batch' | 'both';
  max_batch_size?: number | null;
  group_id?: string | null;
}

interface APIUpdateTriggerRequest {
  name?: string;
  slug?: string | null;
  color?: string;
  description?: string;
  tags?: string[];
  allow_public_events?: boolean;
  public_quota?: {
    hourly_limit?: number;
    daily_limit?: number;
  };
  event_mode?: 'click' | 'batch' | 'both';
  max_batch_size?: number | null;
  group_id?: string | null;
}

export const triggerApi = {
  list: async (tags?: string): Promise<Trigger[]> => {
    const query = tags ? `?tags=${encodeURIComponent(tags)}` : '';
    const response = await httpClient.get<APITriggerResponse[]>(`/triggers${query}`);
    return response.map(mapApiTriggerToDomain);
  },

  get: async (id: string): Promise<Trigger> => {
    const response = await httpClient.get<APITriggerResponse>(`/triggers/${id}`);
    return mapApiTriggerToDomain(response);
  },

  create: async (data: CreateTriggerRequest): Promise<Trigger> => {
    const apiData: APICreateTriggerRequest = {
      name: data.name,
      color: data.color,
      description: data.description,
      tags: data.tags,
      allow_public_events: data.allow_public_events,
      public_quota: data.public_quota,
      event_mode: data.event_mode,
      max_batch_size: data.max_batch_size,
      group_id: data.group_id ?? null,
    };
    const response = await httpClient.post<APITriggerResponse>('/triggers', apiData);
    return mapApiTriggerToDomain(response);
  },

  update: async (id: string, data: UpdateTriggerRequest): Promise<Trigger> => {
    const apiData: APIUpdateTriggerRequest = {
      name: data.name,
      color: data.color,
      description: data.description,
      tags: data.tags,
      allow_public_events: data.allow_public_events,
      public_quota: data.public_quota,
      event_mode: data.event_mode,
      max_batch_size: data.max_batch_size,
      group_id: data.group_id,
    };
    // `slug: null` clears the slug server-side, so only send it when the caller
    // explicitly provided a value (undefined means "leave unchanged").
    if (data.slug !== undefined) apiData.slug = data.slug;
    const response = await httpClient.patch<APITriggerResponse>(`/triggers/${id}`, apiData);
    return mapApiTriggerToDomain(response);
  },

  delete: async (id: string): Promise<void> => {
    await httpClient.delete(`/triggers/${id}`);
  },

  transfer: async (id: string, data: TransferTriggerRequest): Promise<void> => {
    await httpClient.post(`/triggers/${id}/transfer`, {
      target_type: data.targetType,
      target_id: data.targetId,
    });
  },
};
