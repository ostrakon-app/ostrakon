import { useQuery } from '@tanstack/react-query';
import { systemRepository } from '../../infrastructure/repositories';
import { getSystemInfoUseCase } from '../../shared/useCases/system';
import { useAuthStore } from '../stores/authStore';

export const SYSTEM_INFO_QUERY_KEY = ['systemInfo'];

// Build info only changes with a deploy: refetched when the tab regains focus
// (at most once per minute) so the badge and the mismatch banner notice a deploy
// without a reload. The About page refetches on mount. The session boundary
// (endSession) clears the whole cache on logout or account switch.
// Failures stay silent (no retry): the footer badge must never break the layout.
export const SYSTEM_INFO_STALE_MS = 60_000;

export function useSystemInfo() {
  const authenticated = useAuthStore((state) => state.accessToken !== null);
  const getSystemInfo = getSystemInfoUseCase(systemRepository);

  return useQuery({
    queryKey: SYSTEM_INFO_QUERY_KEY,
    queryFn: () => getSystemInfo(),
    enabled: authenticated,
    staleTime: SYSTEM_INFO_STALE_MS,
    gcTime: 10 * 60_000,
    retry: false,
    refetchOnWindowFocus: true,
    refetchOnMount: false,
    refetchOnReconnect: false,
  });
}
