import { useFeatures } from './useFeatures';

export interface PublicTriggersEnabledState {
  // False only when the instance says so. While it loads, and when the endpoint
  // is missing or fails (older API), public triggers count as enabled: that is
  // the behaviour before the switch existed.
  publicTriggersEnabled: boolean;
  // False while the answer is not known yet. A route that must not call /public
  // on an instance that disables it waits for it.
  ready: boolean;
}

export function usePublicTriggersEnabled(): PublicTriggersEnabledState {
  const { data, isPending } = useFeatures();
  return { publicTriggersEnabled: data?.publicTriggers !== false, ready: !isPending };
}
