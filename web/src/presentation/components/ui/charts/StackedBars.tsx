import React from 'react';
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
} from 'recharts';
import type { ChartType } from '@/shared/constants/config';
import { CHART_AXIS_TICK, CHART_TOOLTIP_PROPS } from './chartTheme';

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
  /** `bar` stacks the series; `line` and `area` draw one series per line. */
  chartType?: ChartType;
  /** Formats the values of the tooltip; the raw number by default. */
  formatValue?: (value: number) => string;
}

export const StackedBars: React.FC<StackedBarsProps> = ({
  data,
  series,
  height = 180,
  chartType = 'bar',
  formatValue,
}) => (
  <div style={{ height }} className="w-full">
    <ResponsiveContainer width="100%" height="100%">
      {chartType === 'bar' ? (
        <BarChart data={data} margin={{ top: 8, right: 0, left: 0, bottom: 0 }}>
          <CartesianGrid strokeDasharray="3 3" stroke="var(--color-border)" vertical={false} />
          <XAxis dataKey="label" axisLine={false} tickLine={false} tick={CHART_AXIS_TICK} dy={8} />
          <Tooltip
            cursor={{ fill: 'var(--color-surface-hover)' }}
            {...CHART_TOOLTIP_PROPS}
            formatter={(value) => (formatValue ? formatValue(Number(value)) : value)}
          />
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
      ) : chartType === 'line' ? (
        <LineChart data={data} margin={{ top: 8, right: 0, left: 0, bottom: 0 }}>
          <CartesianGrid strokeDasharray="3 3" stroke="var(--color-border)" vertical={false} />
          <XAxis dataKey="label" axisLine={false} tickLine={false} tick={CHART_AXIS_TICK} dy={8} />
          <Tooltip
            {...CHART_TOOLTIP_PROPS}
            formatter={(value) => (formatValue ? formatValue(Number(value)) : value)}
          />
          {series.map((seriesItem) => (
            <Line
              key={seriesItem.key}
              dataKey={seriesItem.key}
              name={seriesItem.label}
              stroke={seriesItem.color}
              strokeWidth={2}
              dot={false}
              activeDot={{ r: 4, strokeWidth: 0 }}
              animationDuration={400}
            />
          ))}
        </LineChart>
      ) : (
        <AreaChart data={data} margin={{ top: 8, right: 0, left: 0, bottom: 0 }}>
          <CartesianGrid strokeDasharray="3 3" stroke="var(--color-border)" vertical={false} />
          <XAxis dataKey="label" axisLine={false} tickLine={false} tick={CHART_AXIS_TICK} dy={8} />
          <Tooltip
            {...CHART_TOOLTIP_PROPS}
            formatter={(value) => (formatValue ? formatValue(Number(value)) : value)}
          />
          {series.map((seriesItem) => (
            <Area
              key={seriesItem.key}
              dataKey={seriesItem.key}
              name={seriesItem.label}
              stackId="stack"
              stroke={seriesItem.color}
              fill={seriesItem.color}
              fillOpacity={0.15}
              strokeWidth={2}
              activeDot={{ r: 4, strokeWidth: 0 }}
              animationDuration={400}
            />
          ))}
        </AreaChart>
      )}
    </ResponsiveContainer>
  </div>
);
