import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { CreateInvitationRequest } from '../../domain/entities/Invitation';
import { invitationApi } from '../../infrastructure/api/invitationApi';
import { events, track } from '../../lib/umami';

export const INVITATIONS_QUERY_KEY = ['invitations'];

export function useInvitations(triggerId: string) {
  return useQuery({
    queryKey: [...INVITATIONS_QUERY_KEY, triggerId],
    queryFn: () => invitationApi.list(triggerId),
    enabled: !!triggerId,
  });
}

export function useCreateInvitation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ triggerId, data }: { triggerId: string; data: CreateInvitationRequest }) =>
      invitationApi.create(triggerId, data),
    onSuccess: (_, { triggerId }) => {
      track(events.triggerShare);
      queryClient.invalidateQueries({ queryKey: [...INVITATIONS_QUERY_KEY, triggerId] });
    },
  });
}

export function useDeleteInvitation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ triggerId, invitationId }: { triggerId: string; invitationId: string }) =>
      invitationApi.delete(triggerId, invitationId),
    onSuccess: (_, { triggerId }) => {
      queryClient.invalidateQueries({ queryKey: [...INVITATIONS_QUERY_KEY, triggerId] });
    },
  });
}

export function useAcceptInvitation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (token: string) => invitationApi.accept(token),
    onSuccess: () => {
      track(events.invitationAccept);
      queryClient.invalidateQueries({ queryKey: ['triggers'] });
    },
  });
}
