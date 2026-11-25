import { Zap } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { resolveChartColor } from '@/shared/utils/chartColor';
import { PublicTriggerWithStats } from '../../../domain/entities/Trigger';
import { useCreatePublicEvent } from '../../hooks/usePublicTriggers';
import { Badge } from '../ui/Badge';
import { Button } from '../ui/Button';

interface PublicTriggerCardProps {
  trigger: PublicTriggerWithStats;
  /** The "all time" window has no in-range count: hide the second number. */
  showInRange?: boolean;
}

export const PublicTriggerCard: React.FC<PublicTriggerCardProps> = ({
  trigger,
  showInRange = true,
}) => {
  const navigate = useNavigate();
  const { t } = useTranslation('common');
  const createEventMutation = useCreatePublicEvent();

  const handleFireEvent = async () => {
    try {
      await createEventMutation.mutateAsync({ triggerId: trigger.id });
      toast.success(t('explore.eventFired'));
    } catch {
      toast.error(t('explore.eventFireFailed'));
    }
  };

  return (
    <article
      role="group"
      aria-label={trigger.name}
      className="relative flex h-full flex-col gap-2 rounded-lg border border-border bg-surface p-3.5 px-4 transition-colors hover:border-border-strong"
    >
      <div className="flex items-center gap-2">
        <span
          className="size-2 shrink-0 rounded-sm"
          style={{ backgroundColor: resolveChartColor(trigger.color).cssVar }}
          aria-hidden="true"
        />
        {/* Stretched link: the pseudo-element covers the card, so the whole
            surface navigates while the actions below stay real buttons. */}
        <Link
          to={`/explore/${trigger.id}`}
          className="flex-1 truncate rounded-sm font-semibold text-text-primary after:absolute after:inset-0 after:content-[''] focus-visible:ring-2 focus-visible:ring-primary focus-visible:outline-none"
        >
          {trigger.name}
        </Link>
        <Badge variant={trigger.allowPublicEvents ? 'success' : 'neutral'}>
          {trigger.allowPublicEvents ? t('explore.open') : t('explore.readOnly')}
        </Badge>
      </div>

      <p className="min-h-[34px] text-xs text-text-secondary line-clamp-2">
        {trigger.description ?? ''}
      </p>

      {trigger.tags.length > 0 && (
        <div className="flex flex-wrap gap-1">
          {trigger.tags.map((tag) => (
            <span
              key={tag}
              className="rounded-full bg-surface-elevated px-2 py-0.5 font-mono text-xs text-text-secondary"
            >
              #{tag}
            </span>
          ))}
        </div>
      )}

      <div className="flex items-end justify-between gap-2">
        <p className="text-3xl font-bold leading-none tracking-tight text-text-primary tabular-nums">
          {trigger.totalEvents.toLocaleString()}
        </p>
        <span className="text-right font-mono text-xs text-text-secondary">
          {showInRange && (
            <>
              {trigger.statsUnavailable ? (
                <span title={t('statsUnavailable')} aria-label={t('statsUnavailable')}>
                  —
                </span>
              ) : (
                trigger.count.toLocaleString()
              )}{' '}
              ·{' '}
            </>
          )}
          {t('explore.byOwner', { owner: trigger.owner })}
        </span>
      </div>

      <div className="relative z-10 mt-auto flex gap-2">
        {trigger.allowPublicEvents && (
          <Button
            className="flex-1"
            icon={<Zap className="size-4" />}
            disabled={createEventMutation.isPending}
            isLoading={createEventMutation.isPending}
            onClick={handleFireEvent}
          >
            {t('explore.fireEvent')}
          </Button>
        )}
        <Button
          className="flex-1"
          variant="outline"
          onClick={() => navigate(`/explore/${trigger.id}`)}
        >
          {t('explore.viewDetails')}
        </Button>
      </div>
    </article>
  );
};
