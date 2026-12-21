import { useQuery } from '@tanstack/react-query';
import { systemRepository } from '../../infrastructure/repositories';
import { getSystemFeaturesUseCase } from '../../shared/useCases/system';

export const SYSTEM_FEATURES_QUERY_KEY = ['systemFeatures'];

// The instance switches only change with a config change and a restart, and the
// endpoint shares the public rate limiter with /auth and /public: one request
// per page load at most. No focus, mount or reconnect refetch, and no retry
// (an older API answers 404: callers fall back to the current behaviour).
// Unlike useSystemInfo it is not gated on a session.
export function useFeatures() {
  const getFeatures = getSystemFeaturesUseCase(systemRepository);

  return useQuery({
    queryKey: SYSTEM_FEATURES_QUERY_KEY,
    queryFn: () => getFeatures(),
    staleTime: Infinity,
    gcTime: Infinity,
    retry: false,
    // An errored query with no data refetches on every new observer otherwise: a
    // 429 or 5xx would feed itself across the many components that mount this.
    retryOnMount: false,
    refetchOnWindowFocus: false,
    refetchOnMount: false,
    refetchOnReconnect: false,
  });
}
