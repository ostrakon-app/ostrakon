import React from 'react';

export interface PunchCell {
  value: number;
  label?: string;
}

export interface PunchRow {
  day: string;
  cells: PunchCell[];
}

interface PunchcardProps {
  rows: PunchRow[];
  color?: string;
  axisLabels?: string[];
  onCellClick?: (day: string, hourIndex: number) => void;
  className?: string;
}

export const Punchcard: React.FC<PunchcardProps> = ({
  rows,
  color = 'var(--color-primary)',
  axisLabels = ['00h', '06h', '12h', '18h', '23h'],
  onCellClick,
  className = '',
}) => {
  const max = rows.reduce((current, row) => Math.max(current, ...row.cells.map((cell) => cell.value), 0), 0);

  return (
    <div className={`flex flex-col gap-0.5 ${className}`}>
      {rows.map((row) => (
        <div key={row.day} className="flex items-center gap-0.5">
          <span className="w-8 shrink-0 font-mono text-xs text-text-secondary">{row.day}</span>
          {row.cells.map((cell, index) => {
            const pct = max <= 0 ? 0 : Math.round((cell.value / max) * 100);
            const cellName = cell.label ?? `${row.day} · ${index}h: ${cell.value}`;
            return (
              <button
                key={index}
                type="button"
                title={cellName}
                aria-label={cellName}
                onClick={() => onCellClick?.(row.day, index)}
                style={{
                  backgroundColor:
                    pct > 0
                      ? `color-mix(in srgb, ${color} ${Math.max(pct, 12)}%, transparent)`
                      : 'var(--color-surface-hover)',
                }}
                className="h-4 flex-1 rounded-sm outline-none transition-colors focus-visible:ring-2 focus-visible:ring-primary"
              />
            );
          })}
        </div>
      ))}
      <div className="mt-1 flex justify-between pl-8 font-mono text-xs text-text-secondary">
        {axisLabels.map((label) => (
          <span key={label}>{label}</span>
        ))}
      </div>
    </div>
  );
};
