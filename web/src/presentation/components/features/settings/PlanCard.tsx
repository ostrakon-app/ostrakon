import { Star, BadgeCheck, Building2 } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { LimitsResponse } from '@/domain/entities/Account';

interface PlanCardProps {
  plan?: string;
  limits?: LimitsResponse;
}

const planConfig: Record<string, { name: string; color: string; bg: string; icon: React.ReactNode }> = {
  free: {
    name: 'Free',
    color: 'text-text-secondary',
    bg: 'bg-surface-hover/50',
    icon: <Star className="w-7 h-7" />,
  },
  pro: {
    name: 'Pro',
    color: 'text-primary',
    bg: 'bg-primary/10',
    icon: <Star className="w-7 h-7" />,
  },
  premium: {
    name: 'Premium',
    color: 'text-emerald-400',
    bg: 'bg-emerald-500/10',
    icon: <BadgeCheck className="w-7 h-7" />,
  },
  enterprise: {
    name: 'Enterprise',
    color: 'text-amber-400',
    bg: 'bg-amber-500/10',
    icon: <Building2 className="w-7 h-7" />,
  },
};

export const PlanCard: React.FC<PlanCardProps> = ({ plan = 'free', limits }) => {
  const { t } = useTranslation('settings');
  const config = planConfig[plan] || planConfig.free;

  return (
    <div className={`flex items-center gap-4 p-4 rounded-lg ${config.bg}`}>
      <div className={`size-12 rounded-full flex items-center justify-center ${config.bg} ${config.color}`}>
        {config.icon}
      </div>
      <div className="flex-1">
        <p className={`text-xl font-bold ${config.color}`}>{config.name}</p>
        {limits && (
          <p className="text-text-secondary text-sm">
            {limits.isUnlimited ? t('plan.usage.unlimited') : t('plan.usage.triggersCount', { count: limits.maxTriggers ?? 10 })} |{' '}
            {t('plan.usage.rpm', { value: (limits.rpm ?? 100).toLocaleString() })} | {limits.retention ?? '7'} {t('plan.table.days')}
          </p>
        )}
      </div>
      {plan !== 'enterprise' && (
        <span className={`text-xs px-2 py-1 rounded-full ${config.bg} ${config.color}`}>
          {t('plan.current')}
        </span>
      )}
    </div>
  );
};
