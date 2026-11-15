// Domain entities for Tenants

export interface Tenant {
  id: string;
  name: string;
  slug: string;
  description?: string;
  color?: string;
  ownerId: string;
  plan: string;
  createdAt: string;
  updatedAt: string;
}

export interface TenantWithRole extends Tenant {
  role: TenantRole;
}

export type TenantRole = 'owner' | 'admin' | 'member' | 'viewer';

export interface TenantMember {
  id: string;
  tenantId: string;
  accountId: string;
  role: TenantRole;
  joinedAt: string;
  invitedBy?: string;
}

export interface TenantInvitation {
  id: string;
  tenantId: string;
  token: string;
  tokenPreview?: string;
  role: TenantRole;
  createdAt: string;
  createdBy: string;
  expiresAt: string;
  usedAt?: string;
  usedBy?: string;
}

export interface TenantInvitationPreview {
  tenantId: string;
  tenantName: string;
  tenantSlug: string;
  role: TenantRole;
  expiresAt: string;
}

// Request types
export interface CreateTenantRequest {
  name: string;
  slug: string;
  description?: string;
}

export interface UpdateTenantRequest {
  name?: string;
  description?: string;
}

export interface DeleteTenantRequest {
  transferTriggers?: boolean;
}

export interface CreateTenantInvitationRequest {
  role: TenantRole;
  expiresIn?: number; // hours, default 168 (7 days)
}

export interface UpdateMemberRoleRequest {
  role: TenantRole;
}

export interface TransferTriggerRequest {
  targetType: 'account' | 'tenant';
  targetId: string;
}
