import { ArrowUpCircle, ArrowDown, Building2, Bot } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import {
  SettingsSection,
  PlanCard,
  UsageProgressBar,
  PlanComparisonTable,
} from '@/presentation/components/features/settings';
import { Button } from '@/presentation/components/ui/Button';
import { useTriggers } from '@/presentation/hooks/useTriggers';
import { useAuthStore } from '@/presentation/stores/authStore';

export const PlanPage: React.FC = () => {
  const { t } = useTranslation('settings');
  const account = useAuthStore((state) => state.account);
  const { data: triggers = [] } = useTriggers();

  const currentTriggerCount = triggers.length;
  const maxTriggers = account?.limits?.maxTriggers ?? 10;
  const isUnlimited = account?.limits?.isUnlimited ?? false;

  return (
    <div className="flex flex-col gap-8">
      <div>
        <h1 className="text-2xl font-bold text-text-primary">{t('plan.title')}</h1>
        <p className="text-text-secondary mt-1">
          {t('plan.description')}
        </p>
      </div>

      {/* Current Plan */}
      <SettingsSection title={t('plan.currentPlan')}>
        <PlanCard plan={account?.plan} limits={account?.limits} />
      </SettingsSection>

      {/* Usage Analytics */}
      <SettingsSection title={t('plan.usage.title')}>
        <div className="grid gap-4">
          <UsageProgressBar
            label={t('plan.usage.triggers')}
            current={currentTriggerCount}
            max={maxTriggers}
            isUnlimited={isUnlimited}
          />
          <UsageProgressBar
            label={t('plan.usage.apiRequests')}
            current={0}
            max={account?.limits?.rpm ?? 100}
            suffix=" rpm"
            displayValue={`${account?.limits?.rpm?.toLocaleString() ?? 100} rpm max`}
          />
          <UsageProgressBar
            label={t('plan.usage.dataRetention')}
            current={null}
            displayValue={account?.limits?.retention ?? `7 ${t('plan.table.days')}`}
          />
        </div>
      </SettingsSection>

      {/* Plan Comparison */}
      <SettingsSection title={t('plan.comparison')}>
        <PlanComparisonTable currentPlan={account?.plan} />
      </SettingsSection>

      {/* Upgrade/Downgrade Actions */}
      <SettingsSection title={t('plan.changePlan.title')}>
        <div className="flex flex-col gap-4">
          <div className="flex flex-col sm:flex-row gap-3">
            {account?.plan === 'free' && (
              <Button variant="primary" disabled icon={<ArrowUpCircle className="w-5 h-5 mr-2" />}>
                {t('plan.changePlan.upgradeToPro')}
              </Button>
            )}
            {account?.plan === 'pro' && (
              <>
                <Button variant="primary" disabled icon={<ArrowUpCircle className="w-5 h-5 mr-2" />}>
                  {t('plan.changePlan.upgradeToPremium')}
                </Button>
                <Button variant="ghost" disabled icon={<ArrowDown className="w-5 h-5 mr-2" />}>
                  {t('plan.changePlan.downgradeToFree')}
                </Button>
              </>
            )}
            {account?.plan === 'premium' && (
              <>
                <Button variant="primary" disabled icon={<Building2 className="w-5 h-5 mr-2" />}>
                  {t('plan.changePlan.contactEnterprise')}
                </Button>
                <Button variant="ghost" disabled icon={<ArrowDown className="w-5 h-5 mr-2" />}>
                  {t('plan.changePlan.downgradeToPro')}
                </Button>
              </>
            )}
            {account?.plan === 'enterprise' && (
              <Button variant="secondary" disabled icon={<Bot className="w-5 h-5 mr-2" />}>
                {t('plan.changePlan.contactSupport')}
              </Button>
            )}
          </div>
          <p className="text-text-muted text-xs">
            {t('plan.changePlan.billingComingSoon')}
          </p>
        </div>
      </SettingsSection>
    </div>
  );
};
