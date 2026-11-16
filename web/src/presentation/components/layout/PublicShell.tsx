import React, { useEffect } from 'react';
import { useIsAuthenticated } from '../../hooks/useIsAuthenticated';
import { useAuthStore } from '../../stores/authStore';
import { AppShell } from './AppShell';
import { MarketingShell } from './MarketingShell';

interface PublicShellProps {
  children: React.ReactNode;
}

// Public pages need AppShell for authenticated users, MarketingShell for guests.
// When the access token expires (refresh token still valid), attempt one cookie
// refresh before falling back to the guest shell. Keeping the authenticated
// shell mounted whenever an account exists prevents a flash back to marketing
// while the refresh is in flight.
export const PublicShell: React.FC<PublicShellProps> = ({ children }) => {
  const account = useAuthStore((state) => state.account);
  const attemptRefresh = useAuthStore((state) => state.attemptRefresh);
  const isAuthenticated = useIsAuthenticated();

  useEffect(() => {
    if (isAuthenticated || !account) return;
    void attemptRefresh();
  }, [isAuthenticated, account, attemptRefresh]);

  if (isAuthenticated || account) return <AppShell>{children}</AppShell>;
  return <MarketingShell>{children}</MarketingShell>;
};
