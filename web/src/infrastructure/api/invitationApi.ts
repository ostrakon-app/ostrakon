import {
  Invitation,
  CreateInvitationRequest,
} from '../../domain/entities/Invitation';
import { TriggerAccess } from '../../domain/entities/TriggerAccess';
import { httpClient } from './httpClient';

// API response types (snake_case from backend)
interface APIInvitationResponse {
  id: string;
  token: string;
  trigger_id: string;
  permissions: string[];
  created_at: string;
  expires_at: string;
  used: boolean;
  used_at?: string;
  used_by?: string;
}

interface APIInvitationListResponse {
  invitations: APIInvitationResponse[];
}

interface APITriggerAccessResponse {
  id: string;
  trigger_id: string;
  account_id: string;
  permissions: string[];
  granted_at: string;
  granted_by: string;
}

// Mappers
const mapApiInvitationToDomain = (api: APIInvitationResponse): Invitation => ({
  id: api.id,
  token: api.token,
  triggerId: api.trigger_id,
  permissions: api.permissions,
  createdAt: api.created_at,
  expiresAt: api.expires_at,
  used: api.used,
  usedAt: api.used_at,
  usedBy: api.used_by,
});

const mapApiTriggerAccessToDomain = (api: APITriggerAccessResponse): TriggerAccess => ({
  id: api.id,
  triggerId: api.trigger_id,
  accountId: api.account_id,
  permissions: api.permissions,
  grantedAt: api.granted_at,
  grantedBy: api.granted_by,
});

export const invitationApi = {
  // List all invitations for a trigger
  list: async (triggerId: string): Promise<Invitation[]> => {
    const response = await httpClient.get<APIInvitationListResponse>(
      `/triggers/${triggerId}/invitations`
    );
    return response.invitations.map(mapApiInvitationToDomain);
  },

  // Create a new invitation
  create: async (triggerId: string, data: CreateInvitationRequest): Promise<Invitation> => {
    const response = await httpClient.post<APIInvitationResponse>(
      `/triggers/${triggerId}/invitations`,
      data
    );
    return mapApiInvitationToDomain(response);
  },

  // Delete/revoke an invitation
  delete: async (triggerId: string, invitationId: string): Promise<void> => {
    await httpClient.delete(`/triggers/${triggerId}/invitations/${invitationId}`);
  },

  // Accept an invitation (returns the access grant)
  accept: async (token: string): Promise<TriggerAccess> => {
    const response = await httpClient.post<APITriggerAccessResponse>(
      `/invitations/${token}/accept`,
      {}
    );
    return mapApiTriggerAccessToDomain(response);
  },
};
