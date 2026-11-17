import React, { useEffect, useRef, useState } from 'react';
import { Navigate } from 'react-router-dom';
import { useIsAuthenticated } from '../../hooks/useIsAuthenticated';
import { useAuthStore } from '../../stores/authStore';

interface PrivateRouteProps {
  children: React.ReactNode;
}

export const PrivateRoute: React.FC<PrivateRouteProps> = ({ children }) => {
  const hasHydrated = useAuthStore((state) => state._hasHydrated);
  const account = useAuthStore((state) => state.account);
  const isRefreshing = useAuthStore((state) => state.isRefreshing);
  const attemptRefresh = useAuthStore((state) => state.attemptRefresh);
  const isAuthenticated = useIsAuthenticated();
  const [refreshDone, setRefreshDone] = useState(false);
  const refreshStarted = useRef(false);

  useEffect(() => {
    if (!hasHydrated) return;
    if (isAuthenticated) return;
    // No account means user was never logged in — redirect immediately
    if (!account) return;
    if (refreshStarted.current) return;

    refreshStarted.current = true;
    attemptRefresh().then(() => setRefreshDone(true));
  }, [hasHydrated, isAuthenticated, account, attemptRefresh]);

  if (!hasHydrated) return null;

  // Token valid — let through
  if (isAuthenticated) return <>{children}</>;

  // Still refreshing (hydration auto-refresh or PrivateRoute refresh)
  if (isRefreshing || (account && !refreshDone)) return null;

  // No account or refresh failed — redirect
  return <Navigate to="/auth/login" replace />;
};
