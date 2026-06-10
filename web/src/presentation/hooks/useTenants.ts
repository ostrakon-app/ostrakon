import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import {
  CreateTenantRequest,
  UpdateTenantRequest,
  DeleteTenantRequest,
  CreateTenantInvitationRequest,
  UpdateMemberRoleRequest,
} from '../../domain/entities/Tenant';
import { tenantApi } from '../../infrastructure/api/tenantApi';

export const TENANTS_QUERY_KEY = ['tenants'];

// ==================== TENANT MANAGEMENT ====================

export function useTenants() {
  return useQuery({
    queryKey: TENANTS_QUERY_KEY,
    queryFn: () => tenantApi.list(),
  });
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
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: TENANTS_QUERY_KEY });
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
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: TENANTS_QUERY_KEY });
    },
  });
}

// ==================== TENANT INVITATIONS ====================

export function useTenantInvitationPreview(token: string) {
  return useQuery({
    queryKey: ['tenantInvitationPreview', token],
    queryFn: () => tenantApi.previewInvitation(token),
    enabled: !!token,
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
