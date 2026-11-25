import React from 'react';

interface KpiCardProps {
  label: string;
  value: React.ReactNode;
  sub?: React.ReactNode;
  /** `md` is the trigger/public density (20px value); `lg` is the dashboard one (26px). */
  size?: 'md' | 'lg';
  className?: string;
}

const SIZES = {
  md: { card: 'gap-1 px-4 py-3', value: 'text-kpi' },
  lg: { card: 'gap-1.5 px-4 py-3.5', value: 'text-kpi-lg' },
} as const;

export const KpiCard: React.FC<KpiCardProps> = ({
  label,
  value,
  sub,
  size = 'md',
  className = '',
}) => (
  <div
    className={`flex flex-col ${SIZES[size].card} rounded-lg border border-border bg-surface ${className}`}
  >
    <span className="text-xs font-medium uppercase tracking-widest text-text-secondary">{label}</span>
    <p
      className={`${SIZES[size].value} font-bold leading-none tracking-tight text-text-primary tabular-nums`}
    >
      {value}
    </p>
    {sub !== undefined && <div className="text-xs text-text-secondary">{sub}</div>}
  </div>
);
