import React from 'react';
import { useTranslation } from 'react-i18next';
import { SettingsSection } from '@/presentation/components/features/settings';
import { Badge } from '@/presentation/components/ui/Badge';
import { Button } from '@/presentation/components/ui/Button';
import { useTriggers } from '@/presentation/hooks/useTriggers';
import { useAuthStore } from '@/presentation/stores/authStore';

const COMPARISON_PLANS = ['free', 'pro', 'enterprise'] as const;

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
  const { t } = useTranslation(['settings', 'common']);
  const account = useAuthStore((state) => state.account);
  const { data: triggers = [] } = useTriggers();

  const plan = account?.plan ?? 'free';
  const limits = account?.limits;
  const maxTriggers = limits?.maxTriggers ?? 10;
  const isUnlimited = limits?.isUnlimited ?? false;
  const currentTriggerCount = triggers.length;
  const triggersPercent = isUnlimited
    ? 0
    : Math.min((currentTriggerCount / Math.max(maxTriggers, 1)) * 100, 100);

  const isLandingPlan = (id: string): id is 'free' | 'pro' | 'enterprise' =>
    COMPARISON_PLANS.includes(id as (typeof COMPARISON_PLANS)[number]);

  const planName = (id: string) =>
    isLandingPlan(id) ? t(`common:landing.pricing.${id}.name`) : t('settings:plan.planNames.premium');

  const planPrice = (id: string) =>
    isLandingPlan(id) ? t(`common:landing.pricing.${id}.price`) : t('settings:plan.prices.premium');

  const planPeriod = (id: string) =>
    id === 'enterprise' ? '' : isLandingPlan(id) ? t(`common:landing.pricing.${id}.period`) : t('settings:plan.period');

  const usageBars = [
    {
      label: t('settings:plan.usage.triggers'),
      value: isUnlimited
        ? t('settings:plan.usage.unlimited')
        : `${currentTriggerCount} / ${maxTriggers}`,
      percent: triggersPercent,
    },
    {
      label: t('settings:plan.usage.apiRequests'),
      value: t('settings:plan.usage.rpm', { value: (limits?.rpm ?? 100).toLocaleString() }),
      percent: 0,
    },
    {
      label: t('settings:plan.usage.dataRetention'),
      value: `${limits?.retention ?? 7} ${t('settings:plan.table.days')}`,
      percent: 0,
    },
  ];

  return (
    <div className="flex flex-col gap-8">
      <div>
        <h1 className="text-2xl font-bold text-text-primary">{t('settings:plan.title')}</h1>
        <p className="mt-1 text-text-secondary">{t('settings:plan.description')}</p>
      </div>

      <SettingsSection title={t('settings:plan.currentPlan')}>
        <div className="flex flex-col gap-3.5">
          <div className="flex items-center gap-2.5">
            <span className="text-base font-bold text-text-primary">{planName(plan)}</span>
            <Badge variant="primary">{t('settings:plan.currentPlanBadge')}</Badge>
            <div className="flex-1" />
            <span className="text-text-secondary">
              {planPrice(plan)}
              <span className="text-xs text-text-muted">{planPeriod(plan)}</span>
            </span>
          </div>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            {usageBars.map((bar) => (
              <UsageBar key={bar.label} {...bar} />
            ))}
          </div>
        </div>
      </SettingsSection>

      <SettingsSection title={t('settings:plan.comparison')}>
        <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
          {COMPARISON_PLANS.map((id) => {
            const isCurrent = plan === id;
            const rawFeatures = t(`common:landing.pricing.${id}.features`, { returnObjects: true }) as unknown;
            const features = Array.isArray(rawFeatures) ? (rawFeatures as string[]) : [];

            return (
              <div
                key={id}
                className={`flex flex-col gap-2.5 rounded-lg border p-4 ${
                  isCurrent ? 'border-primary' : 'border-border'
                } bg-surface`}
              >
                <div className="flex items-baseline justify-between gap-2">
                  <span className="text-base font-bold text-text-primary">{planName(id)}</span>
                  <span className="text-lg font-bold text-text-primary">
                    {planPrice(id)}
                    {planPeriod(id) && <span className="text-xs font-normal text-text-muted">{planPeriod(id)}</span>}
                  </span>
                </div>
                <div className="flex flex-col">
                  {features.map((feature) => (
                    <div key={feature} className="flex justify-between gap-2 border-t border-border pt-2 pb-1 text-sm text-text-secondary">
                      <span>{feature}</span>
                    </div>
                  ))}
                </div>
                <div className="mt-auto pt-2">
                  {isCurrent ? (
                    <Badge variant="primary">{t('settings:plan.currentPlanBadge')}</Badge>
                  ) : (
                    <Button variant="outline" disabled className="w-full">
                      {t(`common:landing.pricing.${id}.cta`)}
                    </Button>
                  )}
                </div>
              </div>
            );
          })}
        </div>
        <p className="mt-3 text-xs text-text-muted">{t('settings:plan.changePlan.billingComingSoon')}</p>
      </SettingsSection>
    </div>
  );
};
