import React from 'react';

interface KpiCardProps {
  label: string;
  value: React.ReactNode;
  sub?: React.ReactNode;
  icon?: React.ReactNode;
  className?: string;
}

export const KpiCard: React.FC<KpiCardProps> = ({ label, value, sub, icon, className = '' }) => (
  <div className={`flex flex-col gap-1.5 rounded-xl border border-border bg-surface p-4 ${className}`}>
    <div className="flex items-center justify-between gap-2">
      <span className="text-xs font-medium uppercase tracking-widest text-text-muted">{label}</span>
      {icon && <span className="text-text-muted">{icon}</span>}
    </div>
    <p className="text-3xl font-bold leading-none tracking-tight text-text-primary tabular-nums">{value}</p>
    {sub !== undefined && <div className="text-xs text-text-secondary">{sub}</div>}
  </div>
);
