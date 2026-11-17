import { QueryClient } from '@tanstack/react-query';

// Module-level singleton so store-level code (the session boundary in
// authStore) can purge the cache without going through React.
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 0,
      gcTime: 5 * 60 * 1000,
      retry: 1,
      refetchOnWindowFocus: true,
      refetchOnMount: true,
    },
  },
});
