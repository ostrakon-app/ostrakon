import React from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@/presentation/components/ui/Badge';
import { Button } from '@/presentation/components/ui/Button';
import { useTriggers } from '@/presentation/hooks/useTriggers';
import { useAuthStore } from '@/presentation/stores/authStore';
import { PLAN_TIERS, type PlanTierDefinition, type PlanTierId } from '@/shared/constants/plans';

const FALLBACK_TIER = PLAN_TIERS[0];

// Matches info.contact.email in docs/openapi.json. Plans are assigned by the
// team, so the only action is to reach out — there is no purchase flow.
const SUPPORT_EMAIL = 'support@becounted.io';

interface UsageBarProps {
  label: string;
  value: string;
  percent: number;
}

const UsageBar: React.FC<UsageBarProps> = ({ label, value, percent }) => {
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex justify-between gap-2 text-sm">
        <span className="text-text-secondary">{label}</span>
        <span className="font-mono text-xs text-text-primary">{value}</span>
      </div>
      <div className="h-1.5 overflow-hidden rounded-full bg-border">
        <div className="h-full rounded-full bg-primary transition-all" style={{ width: `${Math.min(percent, 100)}%` }} />
      </div>
    </div>
  );
};

const formatPrice = (tier: PlanTierDefinition): string => {
  if (tier.priceMonthly === null) return '';
  return new Intl.NumberFormat('en-US', {
    style: 'currency',
    currency: tier.currency,
    maximumFractionDigits: 0,
  }).format(tier.priceMonthly);
};

export const PlanPage: React.FC = () => {
  const { t } = useTranslation('settings');
  const account = useAuthStore((state) => state.account);
  const { data: triggers = [] } = useTriggers();

  const planId = account?.plan as PlanTierId | undefined;
  const currentTier = PLAN_TIERS.find((tier) => tier.id === planId) ?? FALLBACK_TIER;
  const limits = account?.limits;
  const isUnlimited = limits?.isUnlimited ?? currentTier.isUnlimited;
  const maxTriggers = limits?.maxTriggers ?? currentTier.maxTriggers;
  const rpm = limits?.rpm ?? currentTier.rpm;
  const currentTriggerCount = triggers.length;
  const triggersPercent =
    isUnlimited || maxTriggers === null
      ? 0
      : Math.min((currentTriggerCount / Math.max(maxTriggers, 1)) * 100, 100);

  const unlimited = t('plan.usage.unlimited');

  const formatRetention = (days: number): string =>
    days % 365 === 0
      ? t('plan.retention.years', { count: days / 365 })
      : t('plan.retention.days', { count: days });

  const formatRpm = (value: number | null): string =>
    value === null ? unlimited : t('plan.usage.rpm', { value: value.toLocaleString() });

  const formatCount = (value: number | null): string =>
    value === null ? unlimited : value.toLocaleString();

  const priceLabel = (tier: PlanTierDefinition): string =>
    tier.priceMonthly === null
      ? t('plan.price.onRequest')
      : t('plan.price.perMonth', { price: formatPrice(tier) });

  const usageBars = [
    {
      label: t('plan.usage.triggers'),
      value: isUnlimited || maxTriggers === null ? unlimited : `${currentTriggerCount} / ${maxTriggers}`,
      percent: triggersPercent,
    },
    {
      label: t('plan.usage.apiRequests'),
      value: isUnlimited ? unlimited : formatRpm(rpm),
      percent: 0,
    },
    {
      label: t('plan.usage.dataRetention'),
      value: formatRetention(currentTier.retentionDays),
      percent: 0,
    },
  ];

  const rows: Array<{
    key: string;
    label: string;
    value: (tier: PlanTierDefinition) => string;
  }> = [
    { key: 'triggers', label: t('plan.usage.triggers'), value: (tier) => formatCount(tier.maxTriggers) },
    { key: 'organizations', label: t('plan.limits.organizations'), value: (tier) => formatCount(tier.maxTenants) },
    { key: 'apiRequests', label: t('plan.usage.apiRequests'), value: (tier) => formatRpm(tier.rpm) },
    { key: 'dataRetention', label: t('plan.usage.dataRetention'), value: (tier) => formatRetention(tier.retentionDays) },
  ];

  return (
    <div className="flex flex-col gap-4">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-text-primary">{t('plan.title')}</h1>
        <p className="mt-0.5 text-text-secondary">{t('plan.description')}</p>
      </div>

      <div className="flex flex-col gap-3.5 rounded-lg border border-border bg-surface p-4">
        <div className="flex items-center gap-2.5">
          <span className="text-base font-bold text-text-primary">
            {t(`plan.planNames.${currentTier.id}`)}
          </span>
          <Badge variant="primary">{t('plan.currentPlanBadge')}</Badge>
          <div className="flex-1" />
          <span className="text-sm text-text-secondary">{priceLabel(currentTier)}</span>
        </div>
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
          {usageBars.map((bar) => (
            <UsageBar key={bar.label} {...bar} />
          ))}
        </div>
      </div>

      <div className="grid gap-3 [grid-template-columns:repeat(auto-fit,minmax(220px,1fr))]">
        {PLAN_TIERS.map((tier) => {
          const isCurrent = tier.id === currentTier.id;
          return (
            <div
              key={tier.id}
              className={`flex flex-col gap-2.5 rounded-lg border bg-surface p-4 ${
                isCurrent ? 'border-primary' : 'border-border'
              }`}
            >
              <div className="flex items-baseline justify-between gap-2">
                <span className="text-lg font-bold text-text-primary">{t(`plan.planNames.${tier.id}`)}</span>
                <span className="text-xl font-bold text-text-primary">{priceLabel(tier)}</span>
              </div>
              <div className="flex flex-col gap-2">
                {rows.map((row) => (
                  <div
                    key={row.key}
                    className="flex items-center justify-between gap-2 border-t border-border pt-2"
                  >
                    <span className="text-sm text-text-secondary">{row.label}</span>
                    <span className="font-mono text-sm text-text-primary">{row.value(tier)}</span>
                  </div>
                ))}
              </div>
              {isCurrent ? (
                <Button variant="outline" size="sm" fullWidth disabled className="mt-1">
                  {t('plan.cta.current')}
                </Button>
              ) : (
                <a
                  href={`mailto:${SUPPORT_EMAIL}`}
                  className="mt-1 flex w-full items-center justify-center gap-2 rounded-md border border-border bg-surface-elevated px-2.5 py-1.5 text-xs font-medium text-text-primary transition-colors hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                >
                  {t('plan.cta.contactSupport')}
                </a>
              )}
            </div>
          );
        })}
      </div>

      <p className="text-xs text-text-muted">{t('plan.managedNote')}</p>
    </div>
  );
};
