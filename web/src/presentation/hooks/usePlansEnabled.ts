import { useSystemInfo } from './useSystemInfo';

export interface PlansEnabledState {
  // True only once the system info says plans are on. False while it loads and
  // when it fails: a community instance must never flash plan UI, and a SaaS
  // one only shows it a beat later.
  plansEnabled: boolean;
  // False while the answer is not known yet (loading, or no session yet). A
  // route that must tell "off" from "not loaded" waits for it.
  ready: boolean;
}

export function usePlansEnabled(): PlansEnabledState {
  const { data, isPending } = useSystemInfo();
  return { plansEnabled: data?.plansEnabled === true, ready: !isPending };
}
