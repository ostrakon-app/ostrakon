/**
 * Central resolution of the colour stored on a trigger, group or workspace.
 *
 * The stored value is a user-data hex (the API only accepts `#rrggbb`). The app never
 * draws it: every surface remaps it to one `--os-chart-*` token through
 * `resolveChartColor`, so the same object has the same colour everywhere.
 */

export type ChartToken = 1 | 2 | 3 | 4 | 5 | 6;

export interface ChartColor {
  token: ChartToken;
  /** CSS colour for inline styles, SVG and chart libraries. */
  cssVar: string;
  /** Text and badge label colour (AA on the surfaces, see `--os-chart-N-text`). */
  textClass: string;
  /** Tinted badge background. */
  bgClass: string;
  /** Solid fill (dots, tiles). */
  fillClass: string;
}

// Full class names on purpose: Tailwind only generates classes it can read in the source.
const CHART_COLORS: Record<ChartToken, ChartColor> = {
  1: { token: 1, cssVar: 'var(--color-chart-1)', textClass: 'text-chart-1-text', bgClass: 'bg-chart-1/20', fillClass: 'bg-chart-1' },
  2: { token: 2, cssVar: 'var(--color-chart-2)', textClass: 'text-chart-2-text', bgClass: 'bg-chart-2/20', fillClass: 'bg-chart-2' },
  3: { token: 3, cssVar: 'var(--color-chart-3)', textClass: 'text-chart-3-text', bgClass: 'bg-chart-3/20', fillClass: 'bg-chart-3' },
  4: { token: 4, cssVar: 'var(--color-chart-4)', textClass: 'text-chart-4-text', bgClass: 'bg-chart-4/20', fillClass: 'bg-chart-4' },
  5: { token: 5, cssVar: 'var(--color-chart-5)', textClass: 'text-chart-5-text', bgClass: 'bg-chart-5/20', fillClass: 'bg-chart-5' },
  6: { token: 6, cssVar: 'var(--color-chart-6)', textClass: 'text-chart-6-text', bgClass: 'bg-chart-6/20', fillClass: 'bg-chart-6' },
};

const DEFAULT_TOKEN: ChartToken = 3;

/**
 * The colours the picker offers. `hex` is the historic value saved for the token, so the stored
 * data stays what the API accepts and what existing rows already hold.
 */
export const PICKER_COLORS: ReadonlyArray<{ hex: string; name: string; token: ChartToken }> = [
  { hex: '#ef4444', name: 'Red', token: 1 },
  { hex: '#3b82f6', name: 'Blue', token: 3 },
  { hex: '#22c55e', name: 'Green', token: 6 },
  { hex: '#a855f7', name: 'Purple', token: 4 },
  { hex: '#f59e0b', name: 'Amber', token: 2 },
];

// Dark chart values, only used to find the nearest token of a hex outside the picker list.
const TOKEN_REFERENCE_RGB: Record<ChartToken, [number, number, number]> = {
  1: [0xe0, 0x7a, 0x4f],
  2: [0xdf, 0xab, 0x45],
  3: [0x7a, 0x9b, 0xd4],
  4: [0xa6, 0x56, 0x96],
  5: [0xec, 0xdc, 0xbc],
  6: [0x5c, 0xc3, 0xc4],
};

const parseHex = (value: string): [number, number, number] | null => {
  const match = /^#([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(value.trim());
  if (!match) return null;
  const digits = match[1].length === 3 ? [...match[1]].map((d) => d + d).join('') : match[1];
  const n = parseInt(digits, 16);
  return [(n >> 16) & 0xff, (n >> 8) & 0xff, n & 0xff];
};

/** Token a stored hex is displayed with: exact match, else nearest in RGB, else chart-3. */
export const resolveChartToken = (hex: string | null | undefined): ChartToken => {
  if (!hex) return DEFAULT_TOKEN;
  const exact = PICKER_COLORS.find((c) => c.hex === hex.trim().toLowerCase());
  if (exact) return exact.token;
  const rgb = parseHex(hex);
  if (!rgb) return DEFAULT_TOKEN;
  let best: ChartToken = DEFAULT_TOKEN;
  let bestDistance = Infinity;
  for (const [token, ref] of Object.entries(TOKEN_REFERENCE_RGB)) {
    const distance = ref.reduce((sum, channel, i) => sum + (channel - rgb[i]) ** 2, 0);
    if (distance < bestDistance) {
      bestDistance = distance;
      best = Number(token) as ChartToken;
    }
  }
  return best;
};

export const resolveChartColor = (hex: string | null | undefined): ChartColor =>
  CHART_COLORS[resolveChartToken(hex)];

/** Picker value (a historic hex) to highlight for a stored colour, or null when it has none. */
export const pickerHexFor = (hex: string | null | undefined): string | null => {
  if (!hex) return null;
  const token = resolveChartToken(hex);
  return PICKER_COLORS.find((c) => c.token === token)?.hex ?? null;
};
