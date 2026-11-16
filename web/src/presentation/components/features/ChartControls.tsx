import React from 'react';
import { useTranslation } from 'react-i18next';
import { events, track } from '@/lib/umami';
import { StatsInterval, TimeRange } from '@/shared/constants/config';
import type { ChartControlsState } from '../../hooks/useChartControls';
import { ChartTypeToggle, RangeSelector, Select } from '../ui';

interface ChartControlsProps {
  controls: ChartControlsState;
  className?: string;
}

export const ChartControls: React.FC<ChartControlsProps> = ({ controls, className = '' }) => {
  const { t } = useTranslation('common');

  const handleTimeRangeChange = (range: TimeRange) => {
    track(events.timeRangeChange, { range });
    controls.setTimeRange(range);
  };

  const intervalOptions = controls.intervalOptions.map((value) => ({ value, label: value }));

  return (
    <div className={`flex flex-wrap items-center gap-2 ${className}`}>
      <RangeSelector
        value={controls.timeRange}
        onChange={handleTimeRangeChange}
        customRange={controls.customRange}
        onCustomRangeChange={controls.setCustomRange}
      />
      <Select
        value={controls.interval}
        onChange={(value) => controls.setInterval(value as StatsInterval)}
        options={intervalOptions}
        aria-label={t('chartControls.interval')}
        size="sm"
      />
      <ChartTypeToggle
        value={controls.chartType}
        onChange={(type) => controls.setChartType(type)}
      />
    </div>
  );
};
