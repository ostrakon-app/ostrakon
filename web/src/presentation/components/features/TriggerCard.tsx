import React from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { TriggerWithStats } from '../../../domain/entities/Trigger';
import { Sparkline } from './Sparkline';

interface TriggerCardProps {
  trigger: TriggerWithStats;
  variant?: 'dashboard' | 'explore';
  onTrigger?: () => void;
  onClick?: () => void;
}

export const TriggerCard: React.FC<TriggerCardProps> = ({
  trigger,
  variant = 'dashboard',
  onTrigger,
  onClick,
}) => {
  const { t } = useTranslation('triggers');
  const navigate = useNavigate();

  const isLive = variant === 'dashboard';

  const handleClick = () => {
    if (onClick) {
      onClick();
    } else {
      navigate(`/trigger/${trigger.id}`);
    }
  };

  return (
    <div
      role="button"
      tabIndex={0}
      onClick={handleClick}
      onKeyDown={(e) => e.key === 'Enter' && handleClick()}
      className="flex flex-col gap-4 rounded-lg p-4 bg-surface border border-border hover:border-border-hover hover:bg-surface-hover transition-colors cursor-pointer h-full outline-none focus-visible:ring-2 focus-visible:ring-primary"
    >
      <div className="flex items-start justify-between gap-2">
        <p className="font-semibold text-text-primary text-base leading-snug truncate flex-1">
          {trigger.name}
        </p>
        {isLive && (
          <span className="shrink-0 flex items-center gap-1 text-xs font-medium px-2 py-0.5 rounded-full bg-primary/10 text-primary-text">
            <span className="w-1.5 h-1.5 rounded-full bg-primary animate-pulse" />
            {t('details.live')}
          </span>
        )}
      </div>

      {trigger.tags && trigger.tags.length > 0 && (
        <div className="flex flex-wrap gap-1">
          {trigger.tags.slice(0, 3).map((tag) => (
            <span
              key={tag}
              className="px-2 py-0.5 bg-surface-hover text-text-secondary text-xs rounded-full"
            >
              {tag}
            </span>
          ))}
          {trigger.tags.length > 3 && (
            <span className="text-text-secondary text-xs px-1 self-center">
              +{trigger.tags.length - 3}
            </span>
          )}
        </div>
      )}

      <div className="flex items-end justify-between gap-4 h-12">
        <div>
          {variant === 'explore' && (
            <p className="text-text-secondary text-xs mb-1">
              {t('card.totalEventsAllTime', 'All time')}
            </p>
          )}
          <p className="text-3xl font-bold text-text-primary leading-none tracking-tight">
            {(variant === 'dashboard'
              ? (trigger.count && trigger.count > 0 ? trigger.count : (trigger.totalEvents ?? 0))
              : trigger.totalEvents ?? 0
            ).toLocaleString()}
          </p>
        </div>
        {trigger.trend && (
          <Sparkline
            data={trigger.trend}
            color={trigger.strokeColor || 'var(--color-primary)'}
          />
        )}
      </div>

      <div className="mt-auto pt-2 flex items-center justify-between border-t border-border">
        <span className="text-text-secondary text-xs">
          {t('card.mode', 'Mode')}: {trigger.eventMode}
        </span>
        {variant === 'dashboard' && onTrigger && (
          <button
            onClick={(e) => {
              e.stopPropagation();
              onTrigger();
            }}
            className="text-xs text-primary-text hover:text-primary-text/80 transition-colors font-medium"
          >
            {t('card.fireEvent', 'Fire event')}
          </button>
        )}
        {variant === 'explore' && (
          <span className="text-text-secondary text-xs">
            {t('card.eventsCount', { count: trigger.totalEvents ?? 0 })}
          </span>
        )}
      </div>
    </div>
  );
};
