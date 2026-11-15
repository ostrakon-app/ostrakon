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

export interface StackedSeries {
  key: string;
  label: string;
  color: string;
}

export interface StackedDatum {
  label: string;
  [key: string]: string | number;
}

interface StackedBarsProps {
  data: StackedDatum[];
  series: StackedSeries[];
  height?: number;
}

export const StackedBars: React.FC<StackedBarsProps> = ({ data, series, height = 180 }) => (
  <div style={{ height }} className="w-full">
    <ResponsiveContainer width="100%" height="100%">
      <BarChart data={data} margin={{ top: 8, right: 0, left: 0, bottom: 0 }}>
        <CartesianGrid strokeDasharray="3 3" stroke="var(--color-border)" vertical={false} />
        <XAxis dataKey="label" axisLine={false} tickLine={false} tick={CHART_AXIS_TICK} dy={8} />
        <Tooltip cursor={{ fill: 'var(--color-surface-hover)' }} contentStyle={CHART_TOOLTIP_STYLE} />
        {series.map((seriesItem) => (
          <Bar
            key={seriesItem.key}
            dataKey={seriesItem.key}
            name={seriesItem.label}
            stackId="stack"
            fill={seriesItem.color}
            animationDuration={400}
          />
        ))}
      </BarChart>
    </ResponsiveContainer>
  </div>
);
