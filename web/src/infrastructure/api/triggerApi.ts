import { TransferTriggerRequest } from '../../domain/entities/Tenant';
import {
  Trigger,
  TriggerOwnerType,
  TriggerVisibility,
  CreateTriggerRequest,
  UpdateTriggerRequest,
} from '../../domain/entities/Trigger';
import { useListTruncationStore } from '../../presentation/stores/listTruncationStore';
import { httpClient } from './httpClient';

// API response type (snake_case from backend)
export interface APITriggerResponse {
  id: string;
  name: string;
  slug: string | null;
  color: string | null;
  description?: string;
  tags: string[];
  // account_id and owner_id are absent for a public-only reader.
  account_id?: string;
  owner_type: TriggerOwnerType;
  owner_id?: string;
  owner_name?: string;
  visibility: TriggerVisibility;
  created_at: string;
  updated_at?: string;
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

const OWNER_TYPES: readonly TriggerOwnerType[] = ['account', 'tenant', 'system'];

// The API always sends these, but a stale cache or a proxy can hand back an
// empty value; normalize so the UI never renders an unknown variant or a raw
// i18n key.
const normalizeOwnerType = (value: string | undefined): TriggerOwnerType =>
  OWNER_TYPES.includes(value as TriggerOwnerType) ? (value as TriggerOwnerType) : 'account';

// The explicit `visibility` field is the only source of truth; anything but
// "public" (missing, empty, unknown) reads as private.
const normalizeVisibility = (value: string | undefined): TriggerVisibility =>
  value === 'public' ? 'public' : 'private';

// Mapper
export const mapApiTriggerToDomain = (api: APITriggerResponse): Trigger => {
  const ownerType = normalizeOwnerType(api.owner_type);
  return {
    id: api.id,
    name: api.name,
    slug: api.slug ?? null,
    color: api.color ?? null,
    description: api.description,
    tags: api.tags || [],
    accountId: api.account_id,
    ownerType,
    ownerId: api.owner_id || api.account_id,
    ownerName: api.owner_name || undefined,
    visibility: normalizeVisibility(api.visibility),
    createdAt: api.created_at,
    updatedAt: api.updated_at,
    allowPublicEvents: api.allow_public_events ?? false,
    eventMode: api.event_mode ?? 'both',
    maxBatchSize: api.max_batch_size ?? null,
    totalEvents: api.total_events ?? 0,
    groupId: api.group_id ?? null,
    publicQuota: api.public_quota ?? undefined,
  };
};

// API request type (snake_case for backend)
interface APICreateTriggerRequest {
  name: string;
  color: string;
  description?: string;
  tags?: string[];
  visibility?: TriggerVisibility;
  allow_public_events?: boolean;
  public_quota?: {
    hourly_limit?: number;
    daily_limit?: number;
  };
  event_mode?: 'click' | 'batch' | 'both';
  max_batch_size?: number | null;
  group_id?: string | null;
  owner?: string;
}

interface APIUpdateTriggerRequest {
  name?: string;
  slug?: string | null;
  color?: string;
  description?: string;
  tags?: string[];
  visibility?: TriggerVisibility;
  allow_public_events?: boolean;
  public_quota?: {
    hourly_limit?: number;
    daily_limit?: number;
  };
  event_mode?: 'click' | 'batch' | 'both';
  max_batch_size?: number | null;
  group_id?: string | null;
  version?: string;
}

export const triggerApi = {
  list: async (tags?: string, owner?: string): Promise<Trigger[]> => {
    const query = new URLSearchParams();
    if (tags) query.set('tags', tags);
    if (owner) query.set('owner', owner);
    const qs = query.toString() ? `?${query.toString()}` : '';
    // Only owner=all is capped server-side: read X-Truncated for the notice.
    const response =
      owner === 'all'
        ? await httpClient.get<APITriggerResponse[]>(`/triggers${qs}`, false, (headers) =>
            useListTruncationStore
              .getState()
              .setTriggersTruncated(headers.get('X-Truncated') === 'true'),
          )
        : await httpClient.get<APITriggerResponse[]>(`/triggers${qs}`);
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
      visibility: data.visibility,
      allow_public_events: data.allow_public_events,
      public_quota: data.public_quota,
      event_mode: data.event_mode,
      max_batch_size: data.max_batch_size,
      group_id: data.group_id ?? null,
      owner: data.owner,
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
      visibility: data.visibility,
      allow_public_events: data.allow_public_events,
      public_quota: data.public_quota,
      event_mode: data.event_mode,
      max_batch_size: data.max_batch_size,
      group_id: data.group_id,
      version: data.version,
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
