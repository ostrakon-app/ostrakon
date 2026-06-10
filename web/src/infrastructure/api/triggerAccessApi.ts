import {
  TriggerAccess,
  GrantAccessRequest,
} from '../../domain/entities/TriggerAccess';
import { httpClient } from './httpClient';

// API response types (snake_case from backend)
interface APITriggerAccessResponse {
  id: string;
  trigger_id: string;
  account_id: string;
  permissions: string[];
  granted_at: string;
  granted_by: string;
}

interface APIAccessListResponse {
  accesses: APITriggerAccessResponse[];
}

// Mapper
const mapApiTriggerAccessToDomain = (api: APITriggerAccessResponse): TriggerAccess => ({
  id: api.id,
  triggerId: api.trigger_id,
  accountId: api.account_id,
  permissions: api.permissions,
  grantedAt: api.granted_at,
  grantedBy: api.granted_by,
});

export const triggerAccessApi = {
  // List all access grants for a trigger
  list: async (triggerId: string): Promise<TriggerAccess[]> => {
    const response = await httpClient.get<APIAccessListResponse>(
      `/triggers/${triggerId}/access`
    );
    return response.accesses.map(mapApiTriggerAccessToDomain);
  },

  // Grant direct access to a trigger
  grant: async (triggerId: string, data: GrantAccessRequest): Promise<TriggerAccess> => {
    const response = await httpClient.post<APITriggerAccessResponse>(
      `/triggers/${triggerId}/access`,
      data
    );
    return mapApiTriggerAccessToDomain(response);
  },

  // Revoke access
  revoke: async (triggerId: string, accessId: string): Promise<void> => {
    await httpClient.delete(`/triggers/${triggerId}/access/${accessId}`);
  },
};
