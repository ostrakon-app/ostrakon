import React from 'react';
import { Navigate } from 'react-router-dom';
import { usePlansEnabled } from '@/presentation/hooks/usePlansEnabled';
import { PlanPage } from './PlanPage';

// The plan page exists only when plans are enabled. A community instance sends
// a bookmarked /settings/plan back to the account page; nothing is rendered
// until the system info is known so a SaaS user is not bounced while it loads.
export const PlanRoute: React.FC = () => {
  const { plansEnabled, ready } = usePlansEnabled();
  if (!ready) return null;
  return plansEnabled ? <PlanPage /> : <Navigate to="/settings/account" replace />;
};
