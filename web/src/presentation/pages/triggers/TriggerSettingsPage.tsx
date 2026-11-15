import React from 'react';
import { Navigate, useParams } from 'react-router-dom';

/**
 * Legacy settings route. Trigger settings now live in the Settings tab of the
 * trigger detail page, so old links are redirected there.
 */
export const TriggerSettingsPage: React.FC = () => {
  const { id } = useParams<{ id: string }>();

  if (!id) {
    return <Navigate to="/dashboard" replace />;
  }

  return <Navigate to={`/trigger/${id}?tab=settings`} replace />;
};
