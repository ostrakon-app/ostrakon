import { Folder } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { resolveChartColor } from '@/shared/utils/chartColor';
import { Group } from '../../../domain/entities/Group';

interface GroupCardProps {
  group: Group;
}

export const GroupCard: React.FC<GroupCardProps> = ({ group }) => {
  const { t } = useTranslation('triggers');
  const navigate = useNavigate();

  const handleClick = () => {
    navigate(`/group/${group.id}`);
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
        <div className="flex items-center gap-2 flex-1 min-w-0">
          <span
            className={`${resolveChartColor(group.color).tileTextClass} shrink-0 size-8 rounded-md flex items-center justify-center`}
            style={{ backgroundColor: resolveChartColor(group.color).cssVar }}
          >
            <Folder className="w-4 h-4" />
          </span>
          <p className="font-semibold text-text-primary text-base leading-snug truncate">
            {group.name}
          </p>
        </div>
        <span className="shrink-0 flex items-center gap-1 text-xs font-medium px-2 py-0.5 rounded-full bg-primary/10 text-primary-text">
          <span className="w-1.5 h-1.5 rounded-full bg-primary animate-pulse" />
          {t('details.live')}
        </span>
      </div>

      <div className="flex items-end justify-between gap-4 h-12">
        <div>
          <p className="text-3xl font-bold text-text-primary leading-none tracking-tight">
            {group.totalEvents.toLocaleString()}
          </p>
        </div>
      </div>

      <div className="mt-auto pt-2 flex items-center justify-between border-t border-border">
        <span className="text-text-secondary text-xs">
          {t('groups.card.triggers', { count: group.triggerCount })}
        </span>
        <span className="text-text-secondary text-xs">
          {t('groups.card.totalEvents')}
        </span>
      </div>
    </div>
  );
};
