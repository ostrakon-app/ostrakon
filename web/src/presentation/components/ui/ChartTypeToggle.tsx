import { BarChart2, LineChart } from 'lucide-react';
import React from 'react';
import { events, track } from '@/lib/umami';
import { ChartType } from '@/shared/constants/config';

interface ChartTypeToggleProps {
  value: ChartType;
  onChange: (type: ChartType) => void;
}

export const ChartTypeToggle: React.FC<ChartTypeToggleProps> = ({ value, onChange }) => {
  return (
    <div className="flex bg-surface-hover rounded-lg border border-border">
      <button
        onClick={() => { track(events.chartTypeChange, { type: 'bar' }); onChange('bar'); }}
        className={`p-1 rounded-md transition-all ${
          value === 'bar'
            ? 'bg-surface text-text-primary shadow-sm ring-1 ring-border'
            : 'text-text-secondary hover:text-text-primary hover:bg-surface-hover/50'
        }`}
        title="Bar chart"
      >
        <BarChart2 className="w-5 h-5" />
      </button>
      <button
        onClick={() => { track(events.chartTypeChange, { type: 'line' }); onChange('line'); }}
        className={`p-1 rounded-md transition-all ${
          value === 'line'
            ? 'bg-surface text-text-primary shadow-sm ring-1 ring-border'
            : 'text-text-secondary hover:text-text-primary hover:bg-surface-hover/50'
        }`}
        title="Line chart"
      >
        <LineChart className="w-5 h-5" />
      </button>
    </div>
  );
};
