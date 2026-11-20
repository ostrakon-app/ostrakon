// Domain entities for Tenants

export interface Tenant {
  id: string;
  name: string;
  slug: string;
  description?: string;
  color?: string;
  // Derived server-side from the triggers the tenant owns. Optional so older
  // payloads (and test fixtures) without the field still type-check.
  triggerCount?: number;
  // The caller's role in this tenant. Present on the list and detail payloads;
  // absent on create/update responses.
  role?: TenantRole;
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
  // Display name the account chose (`display_name`), absent when unset: the UI
  // then shows `email`, or the full `accountId` when there is none.
  name?: string;
  email?: string;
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
  // Display name of whoever created the invitation, when they set one.
  inviterDisplayName?: string;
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
  // Hex value. Omitted leaves the colour untouched; an empty string clears it.
  color?: string;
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
