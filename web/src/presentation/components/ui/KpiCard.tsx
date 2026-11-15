import React from 'react';

interface KpiCardProps {
  label: string;
  value: React.ReactNode;
  sub?: React.ReactNode;
  className?: string;
}

export const KpiCard: React.FC<KpiCardProps> = ({ label, value, sub, className = '' }) => (
  <div className={`flex flex-col gap-1 rounded-lg border border-border bg-surface p-3 px-4 ${className}`}>
    <span className="text-xs font-medium uppercase tracking-widest text-text-muted">{label}</span>
    <p className="text-xl font-bold leading-none tracking-tight text-text-primary tabular-nums">{value}</p>
    {sub !== undefined && <div className="text-xs text-text-secondary">{sub}</div>}
  </div>
);
