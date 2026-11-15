import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { CreateGroupRequest, UpdateGroupRequest } from '../../domain/entities/Group';
import { groupApi } from '../../infrastructure/api/groupApi';
import { events, track } from '../../lib/umami';
import { ownerFilterFromWorkspace } from '../../shared/useCases/workspace';
import { useWorkspaceStore } from '../stores/workspaceStore';
import { fallbackToPersonalWorkspace, isForbiddenError } from './workspaceFallback';

export const GROUPS_QUERY_KEY = ['groups'];

export function useGroups() {
  const { t } = useTranslation('common');
  const activeWorkspaceId = useWorkspaceStore((s) => s.activeWorkspaceId);
  const owner = ownerFilterFromWorkspace(activeWorkspaceId);

  return useQuery({
    queryKey: [...GROUPS_QUERY_KEY, { owner }],
    queryFn: async () => {
      try {
        return await groupApi.list(owner);
      } catch (err) {
        if (isForbiddenError(err)) {
          fallbackToPersonalWorkspace(activeWorkspaceId, t('workspace.lostAccess'));
          return [];
        }
        throw err;
      }
    },
  });
}

export function useGroup(id: string) {
  return useQuery({
    queryKey: ['group', id],
    queryFn: () => groupApi.get(id),
    enabled: !!id,
  });
}

export function useGroupTriggers(id: string) {
  return useQuery({
    queryKey: ['group', id, 'triggers'],
    queryFn: () => groupApi.getTriggers(id),
    enabled: !!id,
  });
}

export function useGroupStats(
  id: string,
  params?: { from?: string; to?: string; interval?: string },
) {
  return useQuery({
    queryKey: ['group', id, 'stats', params],
    queryFn: () => groupApi.getStats(id, params),
    enabled: !!id,
  });
}

export function useCreateGroup() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (data: CreateGroupRequest) => groupApi.create(data),
    onSuccess: () => {
      track(events.groupCreate);
      queryClient.invalidateQueries({ queryKey: GROUPS_QUERY_KEY });
    },
  });
}

export function useUpdateGroup() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, data }: { id: string; data: UpdateGroupRequest }) =>
      groupApi.update(id, data),
    onSuccess: (_data, variables) => {
      queryClient.invalidateQueries({ queryKey: GROUPS_QUERY_KEY });
      queryClient.invalidateQueries({ queryKey: ['group', variables.id] });
    },
  });
}

export function useDeleteGroup() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => groupApi.delete(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: GROUPS_QUERY_KEY });
    },
  });
}
