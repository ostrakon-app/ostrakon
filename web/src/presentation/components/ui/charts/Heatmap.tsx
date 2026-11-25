import React from 'react';

export interface HeatmapCell {
  value: number;
  label?: string;
}

export interface HeatmapRow {
  label: string;
  cells: HeatmapCell[];
  total?: number;
}

interface HeatmapProps {
  columns: string[];
  rows: HeatmapRow[];
  color?: string;
  totalLabel: string;
  /** Formats a cell or total value; plain number by default (sums are not integers). */
  formatValue?: (value: number) => string;
  onCellClick?: (rowLabel: string, columnIndex: number) => void;
  className?: string;
}

const intensity = (value: number, max: number) => (max <= 0 ? 0 : Math.round((value / max) * 100));

export const Heatmap: React.FC<HeatmapProps> = ({
  columns,
  rows,
  color = 'var(--color-primary)',
  totalLabel,
  formatValue = String,
  onCellClick,
  className = '',
}) => {
  const max = rows.reduce((current, row) => Math.max(current, ...row.cells.map((cell) => cell.value), 0), 0);
  const gridTemplateColumns = `minmax(0,1fr) repeat(${columns.length}, minmax(0,1fr)) 48px`;

  return (
    <div className={`overflow-x-auto ${className}`}>
      <div className="flex min-w-[480px] flex-col gap-1 font-mono text-xs">
        <div className="grid items-center gap-1 text-text-secondary" style={{ gridTemplateColumns }}>
          <div />
          {columns.map((column) => (
            <div key={column} className="truncate px-0.5 py-1 text-center">
              {column}
            </div>
          ))}
          <div className="py-1 text-right text-text-secondary">{totalLabel}</div>
        </div>
        {rows.map((row) => (
          <div key={row.label} className="grid items-center gap-1" style={{ gridTemplateColumns }}>
            <div className="truncate text-text-secondary">{row.label}</div>
            {row.cells.map((cell, index) => {
              const pct = intensity(cell.value, max);
              const cellName = cell.label ?? `${row.label} · ${columns[index]}: ${formatValue(cell.value)}`;
              return (
                <button
                  key={index}
                  type="button"
                  title={cellName}
                  aria-label={cellName}
                  onClick={() => onCellClick?.(row.label, index)}
                  style={{
                    backgroundColor:
                      pct > 0 ? `color-mix(in srgb, ${color} ${Math.max(pct, 12)}%, transparent)` : undefined,
                  }}
                  className="h-8 rounded-md border border-border text-text-secondary outline-none transition-colors hover:border-border-hover focus-visible:ring-2 focus-visible:ring-primary"
                >
                  {cell.value > 0 ? formatValue(cell.value) : ''}
                </button>
              );
            })}
            <div className="text-right text-text-secondary">
              {formatValue(row.total ?? row.cells.reduce((sum, cell) => sum + cell.value, 0))}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
};
