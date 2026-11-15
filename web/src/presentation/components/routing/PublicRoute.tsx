import React from 'react';
import { Navigate } from 'react-router-dom';
import { useIsAuthenticated } from '../../hooks/useIsAuthenticated';
import { useAuthStore } from '../../stores/authStore';

interface PublicRouteProps {
  children: React.ReactNode;
}

export const PublicRoute: React.FC<PublicRouteProps> = ({ children }) => {
  const hasHydrated = useAuthStore((state) => state._hasHydrated);
  const isAuthenticated = useIsAuthenticated();

  // Wait for hydration before checking auth
  if (!hasHydrated) {
    return null;
  }

  if (isAuthenticated) {
    return <Navigate to="/dashboard" replace />;
  }

  return <>{children}</>;
};
