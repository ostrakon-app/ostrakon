// Mirrors api/internal/core/domain/plan.go (GetPlanLimits, GetUnifiedRPM).
// The API stays authoritative for the signed-in account via GET /auth/me;
// this catalog only describes the tiers for the comparison table.
export type PlanTierId = 'free' | 'premium' | 'enterprise' | 'admin';

export interface PlanTierDefinition {
  id: PlanTierId;
  maxTriggers: number | null; // null = unlimited
  maxTenants: number | null; // null = unlimited
  rpm: number | null; // unified RPM, null = unlimited
  retentionDays: number;
  isUnlimited: boolean;
  // Presentation-only: the API has no billing endpoint, plans are assigned by
  // the team. null means the tier is quoted on request.
  priceMonthly: number | null;
  currency: string;
}

export const PLAN_TIERS: PlanTierDefinition[] = [
  { id: 'free', maxTriggers: 5, maxTenants: 1, rpm: 600, retentionDays: 7, isUnlimited: false, priceMonthly: 0, currency: 'USD' },
  { id: 'premium', maxTriggers: 100, maxTenants: 10, rpm: 12000, retentionDays: 365, isUnlimited: false, priceMonthly: 29, currency: 'USD' },
  { id: 'enterprise', maxTriggers: 500, maxTenants: 50, rpm: 60000, retentionDays: 1095, isUnlimited: false, priceMonthly: null, currency: 'USD' },
  { id: 'admin', maxTriggers: null, maxTenants: null, rpm: null, retentionDays: 3650, isUnlimited: true, priceMonthly: null, currency: 'USD' },
];
