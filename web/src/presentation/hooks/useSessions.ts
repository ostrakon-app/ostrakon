import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { sessionRepository } from '../../infrastructure/repositories';
import {
  getLoginHistoryUseCase,
  getSessionsUseCase,
  revokeSessionUseCase,
} from '../../shared/useCases/sessions';

export const SESSIONS_QUERY_KEY = ['sessions'];
export const LOGIN_HISTORY_QUERY_KEY = ['loginHistory'];

export function useSessions() {
  const getSessions = getSessionsUseCase(sessionRepository);

  return useQuery({
    queryKey: SESSIONS_QUERY_KEY,
    queryFn: () => getSessions(),
  });
}

export function useRevokeSession() {
  const queryClient = useQueryClient();
  const revokeSession = revokeSessionUseCase(sessionRepository);

  return useMutation({
    mutationFn: (id: string) => revokeSession(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: SESSIONS_QUERY_KEY });
      // Revoking records an audit event
      queryClient.invalidateQueries({ queryKey: LOGIN_HISTORY_QUERY_KEY });
    },
  });
}

export function useLoginHistory() {
  const getLoginHistory = getLoginHistoryUseCase(sessionRepository);

  return useInfiniteQuery({
    queryKey: LOGIN_HISTORY_QUERY_KEY,
    queryFn: ({ pageParam }) => getLoginHistory(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => (last.hasMore ? last.nextCursor : undefined),
  });
}
