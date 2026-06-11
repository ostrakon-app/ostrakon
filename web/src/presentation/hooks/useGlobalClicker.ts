import { useQuery, useMutation } from '@tanstack/react-query';
import { SSEConnectionState, TriggerEvent } from '../../domain/entities/SSEEvent';
import { publicTriggerApi } from '../../infrastructure/api/publicTriggerApi';
import { useSSEPublicTriggerBySlug } from './useSSE';

const GLOBAL_CLICKER_SLUG = 'global-clicker';

export interface UseGlobalClickerResult {
  count: number;
  isLoading: boolean;
  isConnected: boolean;
  connectionState: SSEConnectionState;
  increment: () => void;
  isPending: boolean;
  triggerName: string;
  error: Error | null;
  lastEvent: TriggerEvent | null;
}

export function useGlobalClicker(slug: string = GLOBAL_CLICKER_SLUG): UseGlobalClickerResult {
  // 1. Get trigger info by slug to obtain the ID and name
  const {
    data: trigger,
    isLoading: isTriggerLoading,
    error: triggerError,
  } = useQuery({
    queryKey: ['globalClickerTrigger', slug],
    queryFn: () => publicTriggerApi.getBySlug(slug),
    staleTime: 5 * 60 * 1000, // 5 minutes
    retry: 3,
  });

  const triggerId = trigger?.id;

  // 2. Get stats (total count) - uses slug-based cache key for SSE updates
  const {
    isLoading: isStatsLoading,
  } = useQuery({
    queryKey: ['globalClickerStats', slug],
    queryFn: () => {
      if (!triggerId) throw new Error('triggerId is required');
      return publicTriggerApi.getStats(triggerId);
    },
    enabled: !!triggerId,
    staleTime: 0, // Always fresh - SSE will update this
  });

  // 3. Connect to SSE by slug for real-time updates (no need to wait for trigger ID)
  const { connectionState, lastEvent } = useSSEPublicTriggerBySlug(slug, {
    enabled: true,
  });

  // 4. Mutation for clicking - no optimistic update since SSE will handle it
  const { mutate: increment, isPending } = useMutation({
    mutationFn: () => publicTriggerApi.createEventBySlug(slug),
  });

  const isLoading = isTriggerLoading || isStatsLoading;
  const isConnected = connectionState === SSEConnectionState.CONNECTED;
  // Use totalEvents from trigger for all-time count display
  const count = trigger?.totalEvents ?? 0;

  return {
    count,
    isLoading,
    isConnected,
    connectionState,
    increment,
    isPending,
    triggerName: trigger?.name ?? 'Global Clicker',
    error: triggerError as Error | null,
    lastEvent,
  };
}
