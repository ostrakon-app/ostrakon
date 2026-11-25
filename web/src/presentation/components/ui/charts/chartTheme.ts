import type { CSSProperties } from 'react';

export const CHART_AXIS_TICK = { fill: 'var(--color-text-secondary)', fontSize: 10 } as const;

export const CHART_TOOLTIP_STYLE: CSSProperties = {
  backgroundColor: 'var(--color-surface-elevated)',
  border: '1px solid var(--color-border)',
  borderRadius: '8px',
  color: 'var(--color-text-primary)',
  fontSize: '12px',
};

/** Recharts applies its own dark default to item and label text, so both are set explicitly. */
export const CHART_TOOLTIP_ITEM_STYLE: CSSProperties = { color: 'var(--color-text-primary)' };

export const CHART_TOOLTIP_LABEL_STYLE: CSSProperties = { color: 'var(--color-text-secondary)' };

/** Spread onto every Recharts <Tooltip>. */
export const CHART_TOOLTIP_PROPS = {
  contentStyle: CHART_TOOLTIP_STYLE,
  itemStyle: CHART_TOOLTIP_ITEM_STYLE,
  labelStyle: CHART_TOOLTIP_LABEL_STYLE,
} as const;

/** Fallback series palette (Figures rouges chart tokens, no hex). Green stays reserved for live. */
export const CHART_SERIES_COLORS = [
  'var(--color-chart-1)',
  'var(--color-chart-3)',
  'var(--color-chart-2)',
  'var(--color-chart-4)',
  'var(--color-chart-6)',
  'var(--color-chart-5)',
] as const;
