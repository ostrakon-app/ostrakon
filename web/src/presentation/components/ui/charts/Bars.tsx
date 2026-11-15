import React from 'react';
import {
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
} from 'recharts';
import { CHART_AXIS_TICK, CHART_TOOLTIP_STYLE } from './chartTheme';

export interface BarsDatum {
  label: string;
  value: number;
}

interface BarsProps {
  data: BarsDatum[];
  color?: string;
  height?: number;
  formatValue?: (value: number) => string;
}

export const Bars: React.FC<BarsProps> = ({
  data,
  color = 'var(--color-primary)',
  height = 180,
  formatValue,
}) => (
  <div style={{ height }} className="w-full">
    <ResponsiveContainer width="100%" height="100%">
      <BarChart data={data} margin={{ top: 8, right: 0, left: 0, bottom: 0 }}>
        <CartesianGrid strokeDasharray="3 3" stroke="var(--color-border)" vertical={false} />
        <XAxis dataKey="label" axisLine={false} tickLine={false} tick={CHART_AXIS_TICK} dy={8} />
        <Tooltip
          cursor={{ fill: 'var(--color-surface-hover)' }}
          contentStyle={CHART_TOOLTIP_STYLE}
          formatter={(value) => (formatValue ? formatValue(Number(value)) : value)}
        />
        <Bar dataKey="value" fill={color} radius={[4, 4, 0, 0]} animationDuration={400} />
      </BarChart>
    </ResponsiveContainer>
  </div>
);
