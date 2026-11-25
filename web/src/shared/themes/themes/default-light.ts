import type { Theme } from '../types';

export const lightTheme: Theme = {
  id: 'light',
  name: 'Light',
  category: 'light',
  colors: {
    primary:        '#4f46e5',
    primaryHover:   '#4338ca',
    primaryFg:      '#ffffff',
    background:     '#ffffff',
    surface:        '#f8fafc',
    surfaceElevated:'#f1f5f9',
    surfaceHover:   '#e9eef5',
    border:         '#e2e8f0',
    borderStrong:   '#cbd5e1',
    borderHover:    '#94a3b8',
    accentLive:     '#15803d',
    brand:          '#b14d24',
    textPrimary:    '#0f172a',
    textSecondary:  '#475569',
    textMuted:      '#64748b',
    error:          '#dc2626',
    warning:        '#b45309',
    success:        '#16a34a',
    info:           '#2563eb',
  },
};
