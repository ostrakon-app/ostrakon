import { useQuery, useQueries, useMutation, useQueryClient } from '@tanstack/react-query';
import { GrantAccessRequest, TriggerAccess } from '../../domain/entities/TriggerAccess';
import { tenantApi } from '../../infrastructure/api/tenantApi';
import { triggerAccessApi } from '../../infrastructure/api/triggerAccessApi';
import { useTenants } from './useTenants';

export const TRIGGER_ACCESS_QUERY_KEY = ['triggerAccess'];

// Member lists change rarely and the candidate fan-out is one request per
// organization, so keep it out of the focus-refetch path.
const CANDIDATES_STALE_TIME_MS = 5 * 60 * 1000;

export interface GrantCandidate {
  accountId: string;
  tenantName?: string;
}

/**
 * Accounts that can be granted access to a trigger. The API exposes no account
 * directory, so the members of the organizations the caller belongs to are the
 * only resolvable candidate list; the settings form keeps a manual id input as
 * a fallback for accounts outside those organizations.
 *
 * Pass `enabled: false` until the access section is opened: the member fan-out
 * is one request per organization and must not run on every settings mount.
 */
export function useGrantCandidates(enabled: boolean) {
  const { data: tenants = [] } = useTenants();
  const memberQueries = useQueries({
    queries: tenants.map((tenant) => ({
      queryKey: ['tenantMembers', tenant.id],
      queryFn: () => tenantApi.listMembers(tenant.id),
      enabled: enabled && !!tenant.id,
      staleTime: CANDIDATES_STALE_TIME_MS,
    })),
  });

  const candidates = new Map<string, GrantCandidate>();
  memberQueries.forEach((query, index) => {
    const tenantName = tenants[index]?.name;
    query.data?.forEach((member) => {
      if (!candidates.has(member.accountId)) {
        candidates.set(member.accountId, { accountId: member.accountId, tenantName });
      }
    });
  });

  return {
    candidates: [...candidates.values()],
    isLoading: enabled && tenants.length > 0 && memberQueries.some((query) => query.isLoading),
  };
}

export function useTriggerAccess(triggerId: string) {
  return useQuery({
    queryKey: [...TRIGGER_ACCESS_QUERY_KEY, triggerId],
    queryFn: () => triggerAccessApi.list(triggerId),
    enabled: !!triggerId,
  });
}

export function useGrantAccess() {
  const queryClient = useQueryClient();
  const queryKey = (triggerId: string) => [...TRIGGER_ACCESS_QUERY_KEY, triggerId];

  return useMutation({
    mutationFn: ({ triggerId, data }: { triggerId: string; data: GrantAccessRequest }) =>
      triggerAccessApi.grant(triggerId, data),
    // Optimistic: permission chips are toggled one after another, and deriving
    // the next set from the server cache would re-add a permission that a
    // still-in-flight toggle had just removed.
    onMutate: async ({ triggerId, data }) => {
      await queryClient.cancelQueries({ queryKey: queryKey(triggerId) });
      const previous = queryClient.getQueryData<TriggerAccess[]>(queryKey(triggerId));

      queryClient.setQueryData<TriggerAccess[]>(queryKey(triggerId), (current = []) => {
        const existing = current.find((access) => access.accountId === data.account_id);
        if (existing) {
          return current.map((access) =>
            access.accountId === data.account_id
              ? { ...access, permissions: data.permissions }
              : access
          );
        }
        // New grant: the server assigns the real id, the refetch replaces it.
        return [
          ...current,
          {
            id: `pending-${data.account_id}`,
            triggerId,
            accountId: data.account_id,
            permissions: data.permissions,
            grantedAt: new Date().toISOString(),
            grantedBy: '',
          },
        ];
      });

      return { previous };
    },
    onError: (_error, { triggerId }, context) => {
      if (context?.previous) {
        queryClient.setQueryData(queryKey(triggerId), context.previous);
      }
    },
    onSettled: (_, __, { triggerId }) => {
      queryClient.invalidateQueries({ queryKey: queryKey(triggerId) });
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
