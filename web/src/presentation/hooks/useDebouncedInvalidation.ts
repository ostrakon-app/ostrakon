import { useQueryClient, QueryKey } from '@tanstack/react-query';
import { useRef, useCallback } from 'react';

/**
 * Creates a debounced query invalidation function.
 * Multiple rapid invalidation requests are batched into a single delayed invalidation.
 * This prevents rate limiting when many events trigger invalidations in quick succession.
 *
 * @param delay - Debounce delay in milliseconds (default: 500ms)
 * @returns A function to queue query key invalidation
 */
export function useDebouncedInvalidation(delay: number = 500) {
  const queryClient = useQueryClient();
  const pendingKeys = useRef<Set<string>>(new Set());
  const timeoutRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const invalidate = useCallback((queryKey: QueryKey) => {
    // Serialize the query key for deduplication
    const keyString = JSON.stringify(queryKey);
    pendingKeys.current.add(keyString);

    // Clear existing timeout and set a new one
    if (timeoutRef.current) {
      clearTimeout(timeoutRef.current);
    }

    timeoutRef.current = setTimeout(() => {
      // Invalidate all pending keys
      const keysToInvalidate = Array.from(pendingKeys.current);
      pendingKeys.current.clear();
      timeoutRef.current = null;

      keysToInvalidate.forEach((key: string) => {
        const queryKey = JSON.parse(key) as QueryKey;
        queryClient.invalidateQueries({ queryKey });
      });
    }, delay);
  }, [queryClient, delay]);

  return invalidate;
}
