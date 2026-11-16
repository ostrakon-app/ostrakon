import { GeoParams, GeoStats } from '../../domain/entities/Geo';
import {
  Group,
  CreateGroupRequest,
  UpdateGroupRequest,
  GroupStatsResponse,
} from '../../domain/entities/Group';
import { Trigger } from '../../domain/entities/Trigger';
import { APIGeoResponse, geoQueryString, mapGeoResponse } from './eventApi';
import { httpClient } from './httpClient';
import { APITriggerResponse, mapApiTriggerToDomain } from './triggerApi';

interface APIGroupResponse {
  id: string;
  name: string;
  color: string;
  icon: string;
  owner_type: string;
  owner_id: string;
  owner_name?: string;
  trigger_count: number;
  total_events: number;
  created_at: string;
  updated_at: string;
}

// API response type for group stats (snake_case from backend)
interface APIGroupStatsResponse {
  group_id: string;
  from: string;
  to: string;
  total: number;
  buckets: { time: string; count: number }[];
}

const mapApiGroupStatsToDomain = (api: APIGroupStatsResponse): GroupStatsResponse => ({
  groupId: api.group_id,
  from: api.from,
  to: api.to,
  total: api.total,
  buckets: api.buckets,
});

const mapApiGroupToDomain = (api: APIGroupResponse): Group => ({
  id: api.id,
  name: api.name,
  color: api.color,
  icon: api.icon,
  ownerType: api.owner_type,
  ownerId: api.owner_id,
  ownerName: api.owner_name || undefined,
  triggerCount: api.trigger_count,
  totalEvents: api.total_events ?? 0,
  createdAt: api.created_at,
  updatedAt: api.updated_at,
});

export const groupApi = {
  list: async (owner?: string): Promise<Group[]> => {
    const query = owner ? `?owner=${encodeURIComponent(owner)}` : '';
    const response = await httpClient.get<APIGroupResponse[]>(`/groups${query}`);
    return response.map(mapApiGroupToDomain);
  },
  get: async (id: string): Promise<Group> => {
    const response = await httpClient.get<APIGroupResponse>(`/groups/${id}`);
    return mapApiGroupToDomain(response);
  },
  create: async (data: CreateGroupRequest): Promise<Group> => {
    const response = await httpClient.post<APIGroupResponse>('/groups', {
      name: data.name,
      color: data.color,
      icon: data.icon,
      owner: data.owner,
    });
    return mapApiGroupToDomain(response);
  },
  update: async (id: string, data: UpdateGroupRequest): Promise<Group> => {
    const response = await httpClient.patch<APIGroupResponse>(`/groups/${id}`, data);
    return mapApiGroupToDomain(response);
  },
  delete: async (id: string): Promise<void> => {
    await httpClient.delete(`/groups/${id}`);
  },
  getTriggers: async (id: string): Promise<Trigger[]> => {
    const response = await httpClient.get<APITriggerResponse[]>(`/groups/${id}/triggers`);
    return response.map(mapApiTriggerToDomain);
  },
  getStats: async (
    id: string,
    params?: { from?: string; to?: string; interval?: string },
  ): Promise<GroupStatsResponse> => {
    const query = new URLSearchParams();
    if (params?.from) query.set('from', params.from);
    if (params?.to) query.set('to', params.to);
    if (params?.interval) query.set('interval', params.interval);
    const qs = query.toString() ? `?${query.toString()}` : '';
    const response = await httpClient.get<APIGroupStatsResponse>(`/groups/${id}/stats${qs}`);
    return mapApiGroupStatsToDomain(response);
  },
  getGeo: async (id: string, params?: GeoParams): Promise<GeoStats> => {
    const response = await httpClient.get<APIGeoResponse>(`/groups/${id}/geo${geoQueryString(params)}`);
    return mapGeoResponse(response);
  },
};
