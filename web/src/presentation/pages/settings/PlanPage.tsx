import React from 'react';
import { useTranslation } from 'react-i18next';
import { SettingsSection } from '@/presentation/components/features/settings';
import { Badge } from '@/presentation/components/ui/Badge';
import { useTriggers } from '@/presentation/hooks/useTriggers';
import { useAuthStore } from '@/presentation/stores/authStore';
import { PLAN_TIERS, type PlanTierDefinition, type PlanTierId } from '@/shared/constants/plans';

const FALLBACK_TIER = PLAN_TIERS[0];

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
    <div className="flex flex-col gap-8">
      <div>
        <h1 className="text-2xl font-bold text-text-primary">{t('plan.title')}</h1>
        <p className="mt-1 text-text-secondary">{t('plan.description')}</p>
      </div>

      <SettingsSection title={t('plan.currentPlan')}>
        <div className="flex flex-col gap-3.5">
          <div className="flex items-center gap-2.5">
            <span className="text-base font-bold text-text-primary">
              {t(`plan.planNames.${currentTier.id}`)}
            </span>
            <Badge variant="primary">{t('plan.currentPlanBadge')}</Badge>
          </div>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            {usageBars.map((bar) => (
              <UsageBar key={bar.label} {...bar} />
            ))}
          </div>
        </div>
      </SettingsSection>

      <SettingsSection title={t('plan.comparison')}>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[34rem] border-collapse text-sm">
            <thead>
              <tr className="border-b border-border">
                <th
                  scope="col"
                  className="py-2.5 pr-3 text-left text-xs font-semibold uppercase tracking-widest text-text-muted"
                >
                  {t('plan.limits.feature')}
                </th>
                {PLAN_TIERS.map((tier) => (
                  <th
                    key={tier.id}
                    scope="col"
                    className={`px-3 py-2.5 text-center font-medium ${
                      tier.id === currentTier.id ? 'text-primary' : 'text-text-secondary'
                    }`}
                  >
                    <span className="block">{t(`plan.planNames.${tier.id}`)}</span>
                    {tier.id === currentTier.id && (
                      <Badge variant="primary" className="mt-1">
                        {t('plan.currentPlanBadge')}
                      </Badge>
                    )}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <tr key={row.key} className="border-b border-border last:border-0">
                  <th scope="row" className="py-2.5 pr-3 text-left font-normal text-text-secondary">
                    {row.label}
                  </th>
                  {PLAN_TIERS.map((tier) => (
                    <td
                      key={tier.id}
                      className={`px-3 py-2.5 text-center font-mono text-xs ${
                        tier.id === currentTier.id
                          ? 'bg-primary/5 text-text-primary'
                          : 'text-text-secondary'
                      }`}
                    >
                      {row.value(tier)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p className="mt-3 text-xs text-text-muted">{t('plan.managedNote')}</p>
      </SettingsSection>
    </div>
  );
};
