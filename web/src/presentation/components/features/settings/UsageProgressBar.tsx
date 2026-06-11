import React from 'react';
import { useTranslation } from 'react-i18next';

interface UsageProgressBarProps {
  label: string;
  current: number | null;
  max?: number;
  displayValue?: string;
  isUnlimited?: boolean;
  suffix?: string;
}

export const UsageProgressBar: React.FC<UsageProgressBarProps> = ({
  label,
  current,
  max,
  displayValue,
  isUnlimited,
  suffix = '',
}) => {
  const { t } = useTranslation('common');
  const percentage = max && current !== null ? Math.min((current / max) * 100, 100) : 0;
  const isWarning = percentage > 80;
  const isDanger = percentage > 95;

  const getColorClass = () => {
    if (isDanger) return 'text-error';
    if (isWarning) return 'text-warning';
    return 'text-text-primary';
  };

  const getBarColorClass = () => {
    if (isDanger) return 'bg-error';
    if (isWarning) return 'bg-warning';
    return 'bg-primary';
  };

  return (
    <div className="flex flex-col gap-2">
      <div className="flex justify-between text-sm">
        <span className="text-text-secondary">{label}</span>
        <span className={`font-mono ${getColorClass()}`}>
          {displayValue ||
            (isUnlimited
              ? t('unlimited', 'Illimité')
              : `${current?.toLocaleString() ?? 0}${suffix} / ${max?.toLocaleString() ?? 0}${suffix}`)}
        </span>
      </div>
      {!isUnlimited && !displayValue && (
        <div className="h-2 bg-surface-hover rounded-full overflow-hidden">
          <div
            className={`h-full transition-all duration-300 ${getBarColorClass()}`}
            style={{ width: `${percentage}%` }}
          />
        </div>
      )}
    </div>
  );
};
