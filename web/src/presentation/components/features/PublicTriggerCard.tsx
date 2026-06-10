import { Zap } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { PublicTriggerWithStats } from '../../../domain/entities/Trigger';
import { Button } from '../ui/Button';
import { Sparkline } from './Sparkline';

interface PublicTriggerCardProps {
  trigger: PublicTriggerWithStats;
}

export const PublicTriggerCard: React.FC<PublicTriggerCardProps> = ({ trigger }) => {
  const navigate = useNavigate();
  const { t } = useTranslation('common');

  return (
    <div className="flex flex-col gap-4 rounded-xl p-4 bg-surface border border-border hover:border-border-hover transition-colors h-full">
      <div className="flex items-center gap-3">
        <div className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-lg ${trigger.bgClass} ${trigger.colorClass}`}>
          <Zap className="w-4 h-4" />
        </div>
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2">
            <p className="text-text-primary text-base font-semibold leading-normal truncate">{trigger.name}</p>
            {trigger.allowPublicEvents && (
              <span className="px-1.5 py-0.5 bg-success/20 text-success text-[10px] rounded-full font-medium">
                {t('explore.open')}
              </span>
            )}
          </div>
          {trigger.description && (
            <p className="text-text-secondary text-xs truncate">{trigger.description}</p>
          )}
        </div>
      </div>

      <div className="flex items-end justify-between gap-4 h-12">
        <div>
          <p className="text-text-secondary text-xs mb-1">{t('explore.allTimeEvents')}</p>
          <p className="text-text-primary text-4xl font-bold leading-none tracking-tight">
            {trigger.totalEvents.toLocaleString()}
          </p>
        </div>
        {trigger.trend && <Sparkline data={trigger.trend} color={trigger.strokeColor || 'var(--color-primary)'} />}
      </div>

      <div className="mt-auto pt-2">
        <Button
          className="w-full"
          variant="secondary"
          onClick={() => navigate(`/explore/${trigger.id}`)}
        >
          {t('explore.viewDetails')}
        </Button>
      </div>
    </div>
  );
};
