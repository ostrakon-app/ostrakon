import {
  Tenant,
  TenantWithRole,
  TenantMember,
  TenantInvitation,
  TenantInvitationPreview,
  CreateTenantRequest,
  UpdateTenantRequest,
  DeleteTenantRequest,
  CreateTenantInvitationRequest,
  UpdateMemberRoleRequest,
  TenantRole,
} from '../../domain/entities/Tenant';
import { httpClient } from './httpClient';

// API response types (snake_case from backend)
interface APITenantResponse {
  id: string;
  name: string;
  slug: string;
  description?: string;
  color?: string;
  trigger_count?: number;
  role?: TenantRole;
  owner_id: string;
  plan: string;
  created_at: string;
  updated_at: string;
}

interface APITenantWithRoleResponse extends APITenantResponse {
  role: TenantRole;
}

interface APITenantMemberResponse {
  id: string;
  tenant_id: string;
  account_id: string;
  display_name?: string;
  email?: string;
  role: TenantRole;
  joined_at: string;
  invited_by?: string;
}

interface APITenantInvitationResponse {
  id: string;
  tenant_id: string;
  token: string;
  token_preview?: string;
  role: TenantRole;
  created_at: string;
  created_by: string;
  expires_at: string;
  used_at?: string;
  used_by?: string;
}

interface APIInvitationPreviewResponse {
  tenant_id: string;
  tenant_name: string;
  tenant_slug: string;
  role: TenantRole;
  expires_at: string;
  inviter_display_name?: string;
}

// Mappers
const mapTenantToDomain = (api: APITenantResponse): Tenant => ({
  id: api.id,
  name: api.name,
  slug: api.slug,
  description: api.description,
  color: api.color || undefined,
  triggerCount: api.trigger_count,
  role: api.role,
  ownerId: api.owner_id,
  plan: api.plan,
  createdAt: api.created_at,
  updatedAt: api.updated_at,
});

const mapTenantWithRoleToDomain = (api: APITenantWithRoleResponse): TenantWithRole => ({
  ...mapTenantToDomain(api),
  role: api.role,
});

const mapMemberToDomain = (api: APITenantMemberResponse): TenantMember => ({
  id: api.id,
  tenantId: api.tenant_id,
  accountId: api.account_id,
  name: api.display_name,
  email: api.email,
  role: api.role,
  joinedAt: api.joined_at,
  invitedBy: api.invited_by,
});

const mapInvitationToDomain = (api: APITenantInvitationResponse): TenantInvitation => ({
  id: api.id,
  tenantId: api.tenant_id,
  token: api.token,
  tokenPreview: api.token_preview,
  role: api.role,
  createdAt: api.created_at,
  createdBy: api.created_by,
  expiresAt: api.expires_at,
  usedAt: api.used_at,
  usedBy: api.used_by,
});

const mapInvitationPreviewToDomain = (api: APIInvitationPreviewResponse): TenantInvitationPreview => ({
  tenantId: api.tenant_id,
  tenantName: api.tenant_name,
  tenantSlug: api.tenant_slug,
  role: api.role,
  expiresAt: api.expires_at,
  inviterDisplayName: api.inviter_display_name,
});

export const tenantApi = {
  // ==================== TENANT MANAGEMENT ====================

  // List all tenants for authenticated user
  list: async (): Promise<Tenant[]> => {
    const response = await httpClient.get<APITenantResponse[]>('/tenants');
    return response.map(mapTenantToDomain);
  },

  // Create a new tenant
  create: async (data: CreateTenantRequest): Promise<Tenant> => {
    const response = await httpClient.post<APITenantResponse>('/tenants', data);
    return mapTenantToDomain(response);
  },

  // Get tenant details with user's role
  get: async (tenantId: string): Promise<TenantWithRole> => {
    const response = await httpClient.get<APITenantWithRoleResponse>(`/tenants/${tenantId}`);
    return mapTenantWithRoleToDomain(response);
  },

  // Update tenant details
  update: async (tenantId: string, data: UpdateTenantRequest): Promise<Tenant> => {
    const response = await httpClient.patch<APITenantResponse>(`/tenants/${tenantId}`, data);
    return mapTenantToDomain(response);
  },

  // Delete tenant
  delete: async (tenantId: string, data?: DeleteTenantRequest): Promise<void> => {
    await httpClient.delete(`/tenants/${tenantId}`, {
      body: data ? { transfer_triggers: data.transferTriggers } : undefined,
    });
  },

  // ==================== TENANT MEMBERS ====================

  // List tenant members
  listMembers: async (tenantId: string): Promise<TenantMember[]> => {
    const response = await httpClient.get<APITenantMemberResponse[]>(`/tenants/${tenantId}/members`);
    return response.map(mapMemberToDomain);
  },

  // Remove a member from tenant
  removeMember: async (tenantId: string, memberId: string): Promise<void> => {
    await httpClient.delete(`/tenants/${tenantId}/members/${memberId}`);
  },

  // Update member role
  updateMemberRole: async (tenantId: string, memberId: string, data: UpdateMemberRoleRequest): Promise<TenantMember> => {
    const response = await httpClient.patch<APITenantMemberResponse>(
      `/tenants/${tenantId}/members/${memberId}`,
      data
    );
    return mapMemberToDomain(response);
  },

  // Leave a tenant
  leave: async (tenantId: string): Promise<void> => {
    await httpClient.post(`/tenants/${tenantId}/leave`, {});
  },

  // ==================== TENANT INVITATIONS ====================

  // Preview invitation (public, no auth required)
  previewInvitation: async (token: string): Promise<TenantInvitationPreview> => {
    const response = await httpClient.get<APIInvitationPreviewResponse>(
      `/tenants/invitations/${token}`,
      true
    );
    return mapInvitationPreviewToDomain(response);
  },

  // Accept invitation
  acceptInvitation: async (token: string): Promise<TenantMember> => {
    const response = await httpClient.post<APITenantMemberResponse>(`/tenants/invitations/${token}/accept`, {});
    return mapMemberToDomain(response);
  },

  // List invitations for a tenant
  listInvitations: async (tenantId: string): Promise<TenantInvitation[]> => {
    const response = await httpClient.get<APITenantInvitationResponse[]>(`/tenants/${tenantId}/invitations`);
    return response.map(mapInvitationToDomain);
  },

  // Create invitation
  createInvitation: async (tenantId: string, data: CreateTenantInvitationRequest): Promise<TenantInvitation> => {
    const response = await httpClient.post<APITenantInvitationResponse>(
      `/tenants/${tenantId}/invitations`,
      { role: data.role, expires_in: data.expiresIn }
    );
    return mapInvitationToDomain(response);
  },

  // Revoke invitation
  revokeInvitation: async (tenantId: string, invitationId: string): Promise<void> => {
    await httpClient.delete(`/tenants/${tenantId}/invitations/${invitationId}`);
  },
};
