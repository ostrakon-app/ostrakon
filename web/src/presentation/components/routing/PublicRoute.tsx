import React from 'react';
import { Navigate, useSearchParams } from 'react-router-dom';
import { postAuthPath } from '../../../shared/utils/safeRedirect';
import { useIsAuthenticated } from '../../hooks/useIsAuthenticated';
import { useAuthStore } from '../../stores/authStore';

interface PublicRouteProps {
  children: React.ReactNode;
}

export const PublicRoute: React.FC<PublicRouteProps> = ({ children }) => {
  const hasHydrated = useAuthStore((state) => state._hasHydrated);
  const isAuthenticated = useIsAuthenticated();
  const [searchParams] = useSearchParams();

  // Wait for hydration before checking auth
  if (!hasHydrated) {
    return null;
  }

  if (isAuthenticated) {
    return <Navigate to={postAuthPath(searchParams.get('redirect'))} replace />;
  }

  return <>{children}</>;
};
