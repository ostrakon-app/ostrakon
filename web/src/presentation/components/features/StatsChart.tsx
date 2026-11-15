import React from 'react';
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  Line,
  LineChart,
  ResponsiveContainer,
  XAxis,
  Tooltip,
} from 'recharts';
import { ChartType } from '@/shared/constants/config';

interface ChartDataPoint {
  bucket: string;
  count: number;
}

interface StatsChartProps {
  data: ChartDataPoint[];
  chartType: ChartType;
  strokeColor: string;
  isLoading: boolean;
  formatBucket: (bucket: string) => string;
  formatDate: (date: string) => string;
  /** Plot height in pixels; defaults to the historical 256px. */
  height?: number;
}

export const StatsChart: React.FC<StatsChartProps> = ({
  data,
  chartType,
  strokeColor,
  isLoading,
  formatBucket,
  formatDate,
  height = 256,
}) => {
  const color = strokeColor || 'var(--color-primary)';

  const tooltipStyle = {
    backgroundColor: 'var(--color-surface)',
    borderColor: 'var(--color-border)',
    color: 'var(--color-text-primary)',
    borderRadius: '8px',
  };

  const itemStyle = { color: 'var(--color-text-primary)' };

  const commonProps = {
    data,
    margin: { top: 0, right: 0, left: -20, bottom: 0 },
  };

  const xAxisProps = {
    dataKey: 'bucket',
    axisLine: false,
    tickLine: false,
    tick: { fill: 'var(--color-text-muted)', fontSize: 10, fontFamily: 'var(--font-mono)' },
    dy: 10,
    tickFormatter: formatBucket,
  };

  const tooltipProps = {
    cursor: chartType === 'bar' ? { fill: 'var(--color-surface-hover)' } : { stroke: 'var(--color-border)' },
    contentStyle: tooltipStyle,
    itemStyle,
    labelFormatter: (label: string) => formatDate(label),
  };

  return (
    <div className="w-full relative" style={{ height }}>
      {isLoading && (
        <div className="absolute inset-0 flex items-center justify-center bg-surface/80 z-10 rounded-lg">
          <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-text-primary"></div>
        </div>
      )}
      <ResponsiveContainer width="100%" height="100%">
        {chartType === 'bar' ? (
          <BarChart {...commonProps}>
            <XAxis {...xAxisProps} />
            <Tooltip {...tooltipProps} />
            <Bar
              dataKey="count"
              fill={color}
              radius={[2, 2, 0, 0]}
              animationDuration={500}
            />
          </BarChart>
        ) : chartType === 'area' ? (
          <AreaChart {...commonProps}>
            <XAxis {...xAxisProps} />
            <Tooltip {...tooltipProps} />
            <Area
              type="monotone"
              dataKey="count"
              stroke={color}
              strokeWidth={2}
              fill={color}
              fillOpacity={0.15}
              dot={data.length < 2 ? { r: 2 } : false}
              activeDot={{ r: 4, strokeWidth: 0 }}
              animationDuration={500}
            />
          </AreaChart>
        ) : (
          <LineChart {...commonProps}>
            <XAxis {...xAxisProps} />
            <Tooltip {...tooltipProps} />
            <Line
              type="monotone"
              dataKey="count"
              stroke={color}
              strokeWidth={2}
              dot={{ fill: color, strokeWidth: 0, r: 3 }}
              activeDot={{ r: 5, strokeWidth: 0 }}
              animationDuration={500}
            />
          </LineChart>
        )}
      </ResponsiveContainer>
    </div>
  );
};
