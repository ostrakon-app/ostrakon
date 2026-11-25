import React from 'react';

export interface ChartTableRow {
  label: string;
  value: number;
  share: string;
}

interface ChartTableProps {
  rows: ChartTableRow[];
  valueLabel: string;
  eventsLabel: string;
  shareLabel: string;
  /** Formats the value column; plain number by default (sums are not integers). */
  formatValue?: (value: number) => string;
  onRowClick?: (row: ChartTableRow) => void;
  className?: string;
}

export const ChartTable: React.FC<ChartTableProps> = ({
  rows,
  valueLabel,
  eventsLabel,
  shareLabel,
  formatValue = String,
  onRowClick,
  className = '',
}) => (
  <div className={`flex flex-col ${className}`}>
    <div className="grid grid-cols-[minmax(0,1fr)_70px_60px] gap-3 border-b border-border pb-1.5 text-xs font-medium uppercase tracking-widest text-text-secondary">
      <span>{valueLabel}</span>
      <span className="text-right">{eventsLabel}</span>
      <span className="text-right">{shareLabel}</span>
    </div>
    {rows.map((row) => (
      <button
        key={row.label}
        type="button"
        onClick={() => onRowClick?.(row)}
        className={`grid grid-cols-[minmax(0,1fr)_70px_60px] gap-3 border-b border-border py-1.5 font-mono text-xs outline-none last:border-b-0 focus-visible:ring-2 focus-visible:ring-primary ${
          onRowClick ? 'hover:bg-surface-hover' : ''
        }`}
      >
        <span className="truncate text-left text-text-secondary">{row.label}</span>
        <span className="text-right font-semibold text-text-primary tabular-nums">{formatValue(row.value)}</span>
        <span className="text-right text-text-secondary">{row.share}</span>
      </button>
    ))}
  </div>
);
