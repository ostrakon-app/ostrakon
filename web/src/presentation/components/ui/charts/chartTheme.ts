import type { CSSProperties } from 'react';

export const CHART_AXIS_TICK = { fill: 'var(--color-text-muted)', fontSize: 10 } as const;

export const CHART_TOOLTIP_STYLE: CSSProperties = {
  backgroundColor: 'var(--color-surface-elevated)',
  border: '1px solid var(--color-border)',
  borderRadius: '8px',
  color: 'var(--color-text-primary)',
  fontSize: '12px',
};

/** Fallback series palette (token-based, no hex) for callers without their own colors. */
export const CHART_SERIES_COLORS = [
  'var(--color-primary)',
  'var(--color-info)',
  'var(--color-success)',
  'var(--color-warning)',
  'var(--color-error)',
] as const;
