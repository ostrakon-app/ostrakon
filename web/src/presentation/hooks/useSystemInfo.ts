import { useQuery } from '@tanstack/react-query';
import { systemRepository } from '../../infrastructure/repositories';
import { getSystemInfoUseCase } from '../../shared/useCases/system';
import { useAuthStore } from '../stores/authStore';

export const SYSTEM_INFO_QUERY_KEY = ['systemInfo'];

// Fetched once per session: build info only changes with a deploy, and the
// session boundary (endSession) clears the whole cache on logout or account switch.
// Failures stay silent (no retry): the footer badge must never break the layout.
export function useSystemInfo() {
  const authenticated = useAuthStore((state) => state.accessToken !== null);
  const getSystemInfo = getSystemInfoUseCase(systemRepository);

  return useQuery({
    queryKey: SYSTEM_INFO_QUERY_KEY,
    queryFn: () => getSystemInfo(),
    enabled: authenticated,
    staleTime: Infinity,
    gcTime: Infinity,
    retry: false,
    refetchOnWindowFocus: false,
    refetchOnMount: false,
    refetchOnReconnect: false,
  });
}
