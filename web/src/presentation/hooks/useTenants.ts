import { useQuery, useMutation, useQueryClient, useQueries } from '@tanstack/react-query';
import {
  CreateTenantRequest,
  UpdateTenantRequest,
  DeleteTenantRequest,
  CreateTenantInvitationRequest,
  UpdateMemberRoleRequest,
  Tenant,
  TenantRole,
} from '../../domain/entities/Tenant';
import { tenantApi } from '../../infrastructure/api/tenantApi';
import { canCreateInTenantRole } from '../../shared/workspace';

export const TENANTS_QUERY_KEY = ['tenants'];

// ==================== TENANT MANAGEMENT ====================

export function useTenants() {
  return useQuery({
    queryKey: TENANTS_QUERY_KEY,
    queryFn: () => tenantApi.list(),
  });
}

// The caller's role per tenant id. GET /tenants returns no role, so this reads
// `GET /tenants/:id` for each tenant through the same ['tenant', id] key as
// `useTenant` / `useTenantsOverview`: one request per tenant, shared by the
// cache. A role is undefined until its tenant loads.
export function useTenantRoles(): Record<string, TenantRole | undefined> {
  const { data: tenants = [] } = useTenants();

  const queries = useQueries({
    queries: tenants.map((tenant) => ({
      queryKey: ['tenant', tenant.id],
      queryFn: () => tenantApi.get(tenant.id),
      enabled: !!tenant.id,
    })),
  });

  return Object.fromEntries(tenants.map((tenant, index) => [tenant.id, queries[index]?.data?.role]));
}

// Organizations where the caller can create triggers and groups (owner, admin
// or member). Unknown roles are left out until they load.
export function useCreatableTenants(): Tenant[] {
  const { data: tenants = [] } = useTenants();
  const roles = useTenantRoles();
  return tenants.filter((tenant) => canCreateInTenantRole(roles[tenant.id]));
}

export interface TenantOverview {
  tenant: Tenant;
  role?: TenantRole;
  memberCount?: number;
  triggerCount?: number;
}

// Enriches the tenant list with the caller's role and member count. The list
// endpoint only returns tenant metadata, so this composes `useTenant` and
// `useTenantMembers` (same query keys) in parallel for each tenant.
export function useTenantsOverview() {
  const tenantsQuery = useTenants();
  const tenants = tenantsQuery.data ?? [];

  const roleQueries = useQueries({
    queries: tenants.map((tenant) => ({
      queryKey: ['tenant', tenant.id],
      queryFn: () => tenantApi.get(tenant.id),
      enabled: !!tenant.id,
    })),
  });

  const memberQueries = useQueries({
    queries: tenants.map((tenant) => ({
      queryKey: ['tenantMembers', tenant.id],
      queryFn: () => tenantApi.listMembers(tenant.id),
      enabled: !!tenant.id,
    })),
  });

  const overview: TenantOverview[] = tenants.map((tenant, index) => ({
    tenant,
    role: roleQueries[index]?.data?.role,
    memberCount: memberQueries[index]?.data?.length,
    // `trigger_count` ships on the tenant payload itself (BEC-130); the
    // per-tenant `get` call above would return the same value.
    triggerCount: tenant.triggerCount,
  }));

  return {
    ...tenantsQuery,
    overview,
  };
}

export function useTenant(tenantId: string) {
  return useQuery({
    queryKey: ['tenant', tenantId],
    queryFn: () => tenantApi.get(tenantId),
    enabled: !!tenantId,
  });
}

export function useCreateTenant() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (data: CreateTenantRequest) => tenantApi.create(data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: TENANTS_QUERY_KEY });
    },
  });
}

export function useUpdateTenant() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ tenantId, data }: { tenantId: string; data: UpdateTenantRequest }) =>
      tenantApi.update(tenantId, data),
    onSuccess: (_, { tenantId }) => {
      queryClient.invalidateQueries({ queryKey: TENANTS_QUERY_KEY });
      queryClient.invalidateQueries({ queryKey: ['tenant', tenantId] });
    },
  });
}

export function useDeleteTenant() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ tenantId, data }: { tenantId: string; data?: DeleteTenantRequest }) =>
      tenantApi.delete(tenantId, data),
    onSuccess: (_, { tenantId }) => {
      queryClient.invalidateQueries({ queryKey: TENANTS_QUERY_KEY });
      queryClient.invalidateQueries({ queryKey: ['tenant', tenantId] });
      queryClient.invalidateQueries({ queryKey: ['tenantMembers', tenantId] });
    },
  });
}

// ==================== TENANT MEMBERS ====================

export function useTenantMembers(tenantId: string) {
  return useQuery({
    queryKey: ['tenantMembers', tenantId],
    queryFn: () => tenantApi.listMembers(tenantId),
    enabled: !!tenantId,
  });
}

export function useRemoveTenantMember() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ tenantId, memberId }: { tenantId: string; memberId: string }) =>
      tenantApi.removeMember(tenantId, memberId),
    onSuccess: (_, { tenantId }) => {
      queryClient.invalidateQueries({ queryKey: ['tenantMembers', tenantId] });
    },
  });
}

export function useUpdateMemberRole() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ tenantId, memberId, data }: { tenantId: string; memberId: string; data: UpdateMemberRoleRequest }) =>
      tenantApi.updateMemberRole(tenantId, memberId, data),
    onSuccess: (_, { tenantId }) => {
      queryClient.invalidateQueries({ queryKey: ['tenantMembers', tenantId] });
    },
  });
}

export function useLeaveTenant() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (tenantId: string) => tenantApi.leave(tenantId),
    onSuccess: (_, tenantId) => {
      queryClient.invalidateQueries({ queryKey: TENANTS_QUERY_KEY });
      queryClient.invalidateQueries({ queryKey: ['tenant', tenantId] });
      queryClient.invalidateQueries({ queryKey: ['tenantMembers', tenantId] });
    },
  });
}

// ==================== TENANT INVITATIONS ====================

export function useTenantInvitationPreview(token: string) {
  return useQuery({
    queryKey: ['tenantInvitationPreview', token],
    queryFn: () => tenantApi.previewInvitation(token),
    enabled: !!token,
    // A 404 means the token belongs to a trigger invitation (or is invalid);
    // retrying only delays the fallback UI.
    retry: false,
  });
}

export function useAcceptTenantInvitation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (token: string) => tenantApi.acceptInvitation(token),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: TENANTS_QUERY_KEY });
    },
  });
}

export function useTenantInvitations(tenantId: string) {
  return useQuery({
    queryKey: ['tenantInvitations', tenantId],
    queryFn: () => tenantApi.listInvitations(tenantId),
    enabled: !!tenantId,
  });
}

export function useCreateTenantInvitation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ tenantId, data }: { tenantId: string; data: CreateTenantInvitationRequest }) =>
      tenantApi.createInvitation(tenantId, data),
    onSuccess: (_, { tenantId }) => {
      queryClient.invalidateQueries({ queryKey: ['tenantInvitations', tenantId] });
    },
  });
}

export function useRevokeTenantInvitation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ tenantId, invitationId }: { tenantId: string; invitationId: string }) =>
      tenantApi.revokeInvitation(tenantId, invitationId),
    onSuccess: (_, { tenantId }) => {
      queryClient.invalidateQueries({ queryKey: ['tenantInvitations', tenantId] });
    },
  });
}
