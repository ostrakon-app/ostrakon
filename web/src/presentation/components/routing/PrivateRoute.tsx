import React, { useEffect, useState } from 'react';
import { Navigate } from 'react-router-dom';
import { useAuthStore } from '../../stores/authStore';

interface PrivateRouteProps {
  children: React.ReactNode;
}

export const PrivateRoute: React.FC<PrivateRouteProps> = ({ children }) => {
  const hasHydrated = useAuthStore((state) => state._hasHydrated);
  const accessToken = useAuthStore((state) => state.accessToken);
  const tokenExpiry = useAuthStore((state) => state.tokenExpiry);
  const account = useAuthStore((state) => state.account);
  const isRefreshing = useAuthStore((state) => state.isRefreshing);
  const attemptRefresh = useAuthStore((state) => state.attemptRefresh);
  const [refreshStatus, setRefreshStatus] = useState<'idle' | 'refreshing' | 'done'>('idle');

  const isAuthenticated = !!accessToken && !!tokenExpiry && Date.now() < tokenExpiry;

  useEffect(() => {
    if (!hasHydrated) return;
    if (isAuthenticated) return;
    // No account means user was never logged in — redirect immediately
    if (!account) { setRefreshStatus('done'); return; }
    if (refreshStatus !== 'idle') return;

    setRefreshStatus('refreshing');
    attemptRefresh().then(() => setRefreshStatus('done'));
  }, [hasHydrated, isAuthenticated, account, refreshStatus, attemptRefresh]);

  if (!hasHydrated) return null;

  // Token valid — let through
  if (isAuthenticated) return <>{children}</>;

  // Still refreshing (hydration auto-refresh or PrivateRoute refresh)
  if (isRefreshing || (account && refreshStatus !== 'done')) return null;

  // No account or refresh failed — redirect
  return <Navigate to="/auth/login" replace />;
};
