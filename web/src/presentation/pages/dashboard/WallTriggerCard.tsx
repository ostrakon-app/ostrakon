import { Zap } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { SparklineCell } from '@/presentation/components/ui';
import type { TriggerWithStats } from '../../../domain/entities/Trigger';
import type { DashboardTriggerRow } from '../../../domain/models/dashboardModel';
import { TriggerOwnerBadge } from '../../components/features/TriggerOwnerBadge';
import { WorkspaceBadge } from '../../components/features/WorkspaceBadge';
import { useIsAllWorkspace } from '../../hooks/useIsAllWorkspace';
import { formatLastSeen, hasNonAccountOwner } from './dashboardFormat';
import { FlashValue } from './FlashValue';

interface WallTriggerCardProps {
  triggerRow: DashboardTriggerRow;
  onFire: (trigger: TriggerWithStats) => void;
  onOpen: (triggerId: string) => void;
}

export const WallTriggerCard: React.FC<WallTriggerCardProps> = ({
  triggerRow,
  onFire,
  onOpen,
}) => {
  const { t, i18n } = useTranslation('dashboard');
  const isAllWorkspace = useIsAllWorkspace();
  const { trigger, count24h, trend12h, lastEventAt } = triggerRow;
  const color = trigger.strokeColor || 'var(--color-primary)';

  const open = () => onOpen(trigger.id);

  return (
    <div className="group relative flex flex-col gap-1.5 rounded-lg border border-border bg-surface px-4 py-3.5 transition-colors hover:bg-surface-hover">
      <div className="flex min-w-0 items-center gap-1.5">
        <span
          aria-hidden="true"
          className="size-1.5 shrink-0 rounded-sm"
          style={{ backgroundColor: color }}
        />
        <button
          type="button"
          onClick={open}
          title={trigger.name}
          className="min-w-0 cursor-pointer rounded text-left text-sm font-medium text-text-primary outline-none after:absolute after:inset-0 focus-visible:ring-2 focus-visible:ring-primary"
        >
          <span className="block truncate">{trigger.name}</span>
        </button>
        {isAllWorkspace ? (
          <WorkspaceBadge
            ownerType={trigger.ownerType}
            ownerId={trigger.ownerId}
            ownerName={trigger.ownerName}
            className="max-w-[10rem] shrink-0"
          />
        ) : (
          hasNonAccountOwner(trigger) && (
            <TriggerOwnerBadge trigger={trigger} className="max-w-[10rem] shrink-0" />
          )
        )}
        <div className="flex-1" />
        <button
          type="button"
          aria-label={t('wall.fireTitle', { name: trigger.name })}
          title={t('wall.fireTitle', { name: trigger.name })}
          onClick={(event) => {
            event.stopPropagation();
            onFire(trigger);
          }}
          className="pointer-coarse:opacity-100 relative z-10 inline-flex size-6 shrink-0 items-center justify-center rounded-sm text-primary-text opacity-0 outline-none transition-opacity hover:bg-surface-elevated hover:text-primary-hover focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-primary group-hover:opacity-100 group-focus-within:opacity-100"
        >
          <Zap className="size-3.5" />
        </button>
      </div>

      <div className="flex items-end justify-between gap-2">
        {count24h === null ? (
          <span
            title={t('common:statsUnavailable')}
            className="text-kpi-lg font-bold leading-none tracking-tight text-text-secondary tabular-nums"
          >
            —
          </span>
        ) : (
          <FlashValue
            value={count24h}
            className="text-kpi-lg font-bold leading-none tracking-tight tabular-nums"
            defaultColorClass="text-text-primary"
          />
        )}
        <SparklineCell
          data={trend12h}
          color={color}
          className="w-16"
          unavailable={trigger.statsUnavailable}
        />
      </div>

      <div className="text-xs text-text-secondary">
        {t('wall.totalLast', {
          total: trigger.totalEvents.toLocaleString(),
          last: formatLastSeen(lastEventAt, t, i18n.language),
        })}
      </div>
    </div>
  );
};
