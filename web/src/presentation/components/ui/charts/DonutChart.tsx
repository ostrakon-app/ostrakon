import React from 'react';
import { Cell, Pie, PieChart, ResponsiveContainer, Tooltip } from 'recharts';
import { CHART_TOOLTIP_PROPS } from './chartTheme';

export type DonutDatum = {
  label: string;
  value: number;
  color: string;
};

interface DonutChartProps {
  data: DonutDatum[];
  centerValue?: React.ReactNode;
  centerLabel?: React.ReactNode;
  height?: number;
  /** Formats the value shown in the tooltip; the raw number by default. */
  formatValue?: (value: number) => string;
}

export const DonutChart: React.FC<DonutChartProps> = ({
  data,
  centerValue,
  centerLabel,
  height = 180,
  formatValue,
}) => {
  const total = data.reduce((sum, item) => sum + item.value, 0);
  const safeTotal = total || 1;

  return (
    <div className="flex flex-wrap items-center gap-5">
      <div style={{ height, width: height }} className="relative shrink-0">
        <ResponsiveContainer width="100%" height="100%">
          <PieChart>
            <Tooltip
              {...CHART_TOOLTIP_PROPS}
              formatter={(value, name) => [formatValue ? formatValue(Number(value)) : value, name]}
            />
            <Pie
              data={data}
              dataKey="value"
              nameKey="label"
              innerRadius="62%"
              outerRadius="90%"
              paddingAngle={2}
              stroke="none"
              isAnimationActive={false}
            >
              {data.map((item) => (
                <Cell key={item.label} fill={item.color} />
              ))}
            </Pie>
          </PieChart>
        </ResponsiveContainer>
        <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center text-center">
          {centerValue !== undefined && (
            <div className="text-lg font-bold text-text-primary tabular-nums">{centerValue}</div>
          )}
          {centerLabel !== undefined && <div className="text-xs text-text-secondary">{centerLabel}</div>}
        </div>
      </div>
      <div className="flex min-w-36 flex-1 flex-col gap-1.5">
        {data.map((item) => (
          <div key={item.label} className="flex items-center gap-2 font-mono text-xs">
            <span className="h-2 w-2 shrink-0 rounded-sm" style={{ backgroundColor: item.color }} />
            <span title={item.label} className="flex-1 truncate text-text-secondary">{item.label}</span>
            <span className="text-text-secondary">{Math.round((item.value / safeTotal) * 100)}%</span>
          </div>
        ))}
      </div>
    </div>
  );
};
