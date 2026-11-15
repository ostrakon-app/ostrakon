import React from 'react';
import { useTranslation } from 'react-i18next';
import { events, track } from '@/lib/umami';
import { CHART_TYPES, ChartType } from '@/shared/constants/config';

interface ChartTypeToggleProps {
  value: ChartType;
  onChange: (type: ChartType) => void;
  types?: readonly ChartType[];
}

export const ChartTypeToggle: React.FC<ChartTypeToggleProps> = ({
  value,
  onChange,
  types = CHART_TYPES,
}) => {
  const { t } = useTranslation('common');

  const handleChange = (type: ChartType) => {
    track(events.chartTypeChange, { type });
    onChange(type);
  };

  return (
    <div
      role="group"
      aria-label={t('chartType.label')}
      className="flex gap-0.5 rounded-md border border-border bg-background p-0.5"
    >
      {types.map((type) => (
        <button
          key={type}
          type="button"
          onClick={() => handleChange(type)}
          aria-pressed={value === type}
          className={`inline-flex min-h-6 items-center rounded-sm px-2 py-0.5 text-sm font-medium transition-colors ${
            value === type
              ? 'bg-primary text-primary-fg'
              : 'text-text-secondary hover:text-text-primary'
          }`}
        >
          {t(`chartType.${type}`)}
        </button>
      ))}
    </div>
  );
};
