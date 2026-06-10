import React from 'react';
import {
  BarChart,
  Bar,
  LineChart,
  Line,
  ResponsiveContainer,
  XAxis,
  Tooltip,
  CartesianGrid,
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
}

export const StatsChart: React.FC<StatsChartProps> = ({
  data,
  chartType,
  strokeColor,
  isLoading,
  formatBucket,
  formatDate,
}) => {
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
    tick: { fill: 'var(--color-text-muted)', fontSize: 10 },
    dy: 10,
    tickFormatter: formatBucket,
  };

  const tooltipProps = {
    cursor: chartType === 'bar' ? { fill: 'var(--color-surface-hover)' } : { stroke: 'var(--color-border)' },
    contentStyle: tooltipStyle,
    itemStyle,
    labelFormatter: (label: string) => formatDate(label),
  };

  const gridProps = {
    strokeDasharray: '3 3',
    stroke: 'rgba(255,255,255,0.05)',
    vertical: false,
  };

  return (
    <div className="h-64 w-full relative">
      {isLoading && (
        <div className="absolute inset-0 flex items-center justify-center bg-surface/80 z-10 rounded-lg">
          <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-text-primary"></div>
        </div>
      )}
      <ResponsiveContainer width="100%" height="100%">
        {chartType === 'bar' ? (
          <BarChart {...commonProps}>
            <CartesianGrid {...gridProps} />
            <XAxis {...xAxisProps} />
            <Tooltip {...tooltipProps} />
            <Bar
              dataKey="count"
              fill={strokeColor || 'var(--color-primary)'}
              radius={[4, 4, 0, 0]}
              animationDuration={500}
            />
          </BarChart>
        ) : (
          <LineChart {...commonProps}>
            <CartesianGrid {...gridProps} />
            <XAxis {...xAxisProps} />
            <Tooltip {...tooltipProps} />
            <Line
              type="monotone"
              dataKey="count"
              stroke={strokeColor || 'var(--color-primary)'}
              strokeWidth={2}
              dot={{ fill: strokeColor || 'var(--color-primary)', strokeWidth: 0, r: 3 }}
              activeDot={{ r: 5, strokeWidth: 0 }}
              animationDuration={500}
            />
          </LineChart>
        )}
      </ResponsiveContainer>
    </div>
  );
};
