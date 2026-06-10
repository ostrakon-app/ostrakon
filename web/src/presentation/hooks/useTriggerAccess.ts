import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { GrantAccessRequest } from '../../domain/entities/TriggerAccess';
import { triggerAccessApi } from '../../infrastructure/api/triggerAccessApi';

export const TRIGGER_ACCESS_QUERY_KEY = ['triggerAccess'];

export function useTriggerAccess(triggerId: string) {
  return useQuery({
    queryKey: [...TRIGGER_ACCESS_QUERY_KEY, triggerId],
    queryFn: () => triggerAccessApi.list(triggerId),
    enabled: !!triggerId,
  });
}

export function useGrantAccess() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ triggerId, data }: { triggerId: string; data: GrantAccessRequest }) =>
      triggerAccessApi.grant(triggerId, data),
    onSuccess: (_, { triggerId }) => {
      queryClient.invalidateQueries({ queryKey: [...TRIGGER_ACCESS_QUERY_KEY, triggerId] });
    },
  });
}

export function useRevokeAccess() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ triggerId, accessId }: { triggerId: string; accessId: string }) =>
      triggerAccessApi.revoke(triggerId, accessId),
    onSuccess: (_, { triggerId }) => {
      queryClient.invalidateQueries({ queryKey: [...TRIGGER_ACCESS_QUERY_KEY, triggerId] });
    },
  });
}
