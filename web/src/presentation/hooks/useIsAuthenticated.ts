import { useEffect, useState } from 'react';
import { useAuthStore } from '../stores/authStore';

// setTimeout overflows above 2^31-1 ms and fires immediately; clamp the wait.
const MAX_TIMEOUT_MS = 2_147_483_647;

/**
 * Whether the access token is present and not yet expired.
 *
 * The store only changes on login, refresh and logout, so a tab left idle would
 * keep reporting an authenticated user long after the JWT lifetime ran out.
 * This hook schedules a re-render at the expiry instant, so the result flips to
 * `false` without any user action.
 */
export function useIsAuthenticated(): boolean {
  const accessToken = useAuthStore((state) => state.accessToken);
  const tokenExpiry = useAuthStore((state) => state.tokenExpiry);
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    if (!accessToken || !tokenExpiry) return;
    const remaining = tokenExpiry - Date.now();
    if (remaining <= 0) return;

    const timer = setTimeout(() => setNow(Date.now()), Math.min(remaining, MAX_TIMEOUT_MS));
    return () => clearTimeout(timer);
  }, [accessToken, tokenExpiry, now]);

  return !!accessToken && !!tokenExpiry && now < tokenExpiry;
}
