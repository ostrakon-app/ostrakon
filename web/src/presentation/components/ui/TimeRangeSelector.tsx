import React from 'react';
import { events, track } from '@/lib/umami';
import { TimeRange } from '@/shared/constants/config';
import { CustomDateRange } from '@/shared/types/dateRange';
import { RangeSelector } from './RangeSelector';

interface TimeRangeSelectorProps {
  value: TimeRange;
  onChange: (range: TimeRange) => void;
  customRange?: CustomDateRange | null;
  onCustomRangeChange?: (range: CustomDateRange) => void;
}

/**
 * Backwards-compatible wrapper around the shared range control. Kept until the
 * pages migrate to `ChartControls` (BEC-164), then removed.
 */
export const TimeRangeSelector: React.FC<TimeRangeSelectorProps> = ({
  value,
  onChange,
  customRange,
  onCustomRangeChange,
}) => {
  const handleChange = (range: TimeRange) => {
    track(events.timeRangeChange, { range });
    onChange(range);
  };

  return (
    <RangeSelector
      value={value}
      onChange={handleChange}
      customRange={customRange}
      onCustomRangeChange={onCustomRangeChange}
    />
  );
};
