import React from 'react';
import { useTranslation } from 'react-i18next';
import { events, track } from '@/lib/umami';
import { CHART_TYPES, ChartType } from '@/shared/constants/config';
import { SegmentedControl } from './SegmentedControl';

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

  const handleChange = (next: string) => {
    const type = next as ChartType;
    track(events.chartTypeChange, { type });
    onChange(type);
  };

  return (
    <SegmentedControl
      aria-label={t('chartType.label')}
      value={value}
      onChange={handleChange}
      options={types.map((type) => ({ value: type, label: t(`chartType.${type}`) }))}
    />
  );
};
