import React from 'react';

interface StatsCardProps {
  label: string;
  value: string | number;
  delta?: string;
  deltaPositive?: boolean;
  icon?: React.ReactNode;
}

export const StatsCard: React.FC<StatsCardProps> = ({
  label,
  value,
  delta,
  deltaPositive,
  icon,
}) => {
  return (
    <div className="bg-surface border border-border rounded-lg p-6 flex flex-col gap-3">
      <div className="flex items-center justify-between">
        <span className="text-text-secondary text-xs uppercase tracking-wider font-medium">
          {label}
        </span>
        {icon && <span className="text-text-secondary">{icon}</span>}
      </div>
      <p className="text-3xl font-bold text-text-primary mt-1 leading-none">
        {typeof value === 'number' ? value.toLocaleString() : value}
      </p>
      {delta && (
        <p className={`text-xs font-medium ${
          deltaPositive === true ? 'text-success' : deltaPositive === false ? 'text-error' : 'text-text-secondary'
        }`}>
          {delta}
        </p>
      )}
    </div>
  );
};
