import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { resolveChartColor } from '../../utils/chartColor';
import { contrastRatio } from '../contrast';
import { darkTheme } from '../themes/default-dark';
import { lightTheme } from '../themes/default-light';
import type { ThemeColors } from '../types';

const AA_TEXT = 4.5;

const indexCss = readFileSync(resolve(process.cwd(), 'src/index.css'), 'utf8');

/** Reads the `--os-*` declarations of the block that opens with `selector` in index.css. */
const readTokens = (selector: string): Record<string, string> => {
  const start = indexCss.indexOf(`${selector} {`);
  if (start === -1) throw new Error(`Block "${selector}" not found in index.css`);
  const block = indexCss.slice(start, indexCss.indexOf('}', start));
  const tokens: Record<string, string> = {};
  for (const [, name, value] of block.matchAll(/--os-([a-z0-9-]+):\s*([^;]+);/g)) {
    tokens[name] = value.trim();
  }
  return tokens;
};

/** Alpha composite of `fg` over `bg` (both #rrggbb), as the browser paints `bg-chart-N/NN`. */
const blend = (fg: string, bg: string, alpha: number): string => {
  const channels = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
  const mixed = channels(fg).map((c, i) => Math.round(c * alpha + channels(bg)[i] * (1 - alpha)));
  return `#${mixed.map((c) => c.toString(16).padStart(2, '0')).join('')}`;
};

// A stored hex that resolves to each token (chart-5 is not offered by the picker).
const HEX_OF_TOKEN = ['#ef4444', '#f59e0b', '#3b82f6', '#a855f7', '#ecdcbc', '#22c55e'];

/** Opacity of the tinted badge background the app really applies (`bg-chart-N/10` is 0.1). */
const tintAlpha = (token: number): number => {
  const { bgClass } = resolveChartColor(HEX_OF_TOKEN[token - 1]);
  const match = new RegExp(`^bg-chart-${token}/(\\d+)$`).exec(bgClass);
  if (!match) throw new Error(`Unexpected bgClass "${bgClass}" for chart-${token}`);
  return Number(match[1]) / 100;
};

const themes = [
  { name: 'dark', tokens: readTokens(':root') },
  { name: 'light', tokens: readTokens('[data-theme="light"]') },
];

// text-muted is excluded on purpose: it is for disabled text and placeholders only.
const pairs: ReadonlyArray<readonly [string, string]> = [
  ...['background', 'surface', 'surface-elevated'].flatMap((bg) => [
    ['text-primary', bg] as const,
    ['text-secondary', bg] as const,
  ]),
  ['primary-fg', 'primary'],
  ['primary-fg', 'primary-hover'],
  ['accent-live', 'background'],
  ['success', 'background'],
  ['error', 'background'],
  ['warning', 'background'],
  ['info', 'background'],
  // Text colours the app uses on top of the pairs above.
  ['primary-text', 'background'],
  ['primary-text', 'surface'],
  ['error-fg', 'error'],
  ['warning-fg', 'warning'],
  // Series colour used as text or badge label (colorClass of the triggers).
  ...[1, 2, 3, 4, 5, 6].flatMap((n) =>
    ['background', 'surface', 'surface-elevated'].map((bg) => [`chart-${n}-text`, bg] as const),
  ),
];

describe.each(themes)('$name theme contrast (WCAG AA, 4.5:1)', ({ tokens }) => {
  it.each(pairs)('%s on %s', (fg, bg) => {
    expect(tokens[fg], `--os-${fg} is defined`).toBeDefined();
    expect(tokens[bg], `--os-${bg} is defined`).toBeDefined();
    expect(contrastRatio(tokens[fg], tokens[bg])).toBeGreaterThanOrEqual(AA_TEXT);
  });
});

const chartTokens = [1, 2, 3, 4, 5, 6] as const;
const tintSurfaces = ['background', 'surface', 'surface-elevated'] as const;

describe.each(themes)('$name theme chart badges and tiles (WCAG AA, 4.5:1)', ({ tokens }) => {
  // Badge: `text-chart-N-text` on `bg-chart-N/xx` laid over the page or a surface.
  it.each(chartTokens.flatMap((n) => tintSurfaces.map((bg) => [n, bg] as const)))(
    'chart-%i-text on its tint over %s',
    (n, bg) => {
      const tint = blend(tokens[`chart-${n}`], tokens[bg], tintAlpha(n));
      expect(contrastRatio(tokens[`chart-${n}-text`], tint)).toBeGreaterThanOrEqual(AA_TEXT);
    },
  );

  // Tile: `tileTextClass` (text-chart-N-fg) on the solid `bg-chart-N` fill.
  it.each(chartTokens)('chart-%i-fg on its fill', (n) => {
    expect(resolveChartColor(HEX_OF_TOKEN[n - 1]).tileTextClass).toBe(`text-chart-${n}-fg`);
    expect(tokens[`chart-${n}-fg`], `--os-chart-${n}-fg is defined`).toBeDefined();
    expect(contrastRatio(tokens[`chart-${n}-fg`], tokens[`chart-${n}`])).toBeGreaterThanOrEqual(AA_TEXT);
  });
});

// Syntax colours of the code blocks (codeTheme.ts) on the block background.
const CODE_TOKENS = ['keyword', 'string', 'function', 'number', 'property', 'flag', 'variable'] as const;

describe.each(themes)('$name theme code block syntax (WCAG AA, 4.5:1)', ({ tokens }) => {
  it.each(CODE_TOKENS.flatMap((n) => ['background', 'surface'].map((bg) => [n, bg] as const)))(
    'code-%s on %s',
    (name, bg) => {
      expect(tokens[`code-${name}`], `--os-code-${name} is defined`).toBeDefined();
      expect(contrastRatio(tokens[`code-${name}`], tokens[bg])).toBeGreaterThanOrEqual(AA_TEXT);
    },
  );
});

describe('code block theme', () => {
  const used = [...readFileSync(resolve(process.cwd(), 'src/presentation/components/features/docs/codeTheme.ts'), 'utf8')
    .matchAll(/var\(--os-([a-z0-9-]+)\)/g)].map((m) => m[1]);

  it.each(themes)('resolves every colour to a defined --os token in the $name theme', ({ tokens }) => {
    expect(used.length).toBeGreaterThan(0);
    for (const name of new Set(used)) expect(tokens[name], `--os-${name}`).toBeDefined();
  });

  it('uses every code-* token declared in index.css', () => {
    for (const name of CODE_TOKENS) expect(used).toContain(`code-${name}`);
  });
});

describe('contrastRatio', () => {
  it('matches the WCAG reference values', () => {
    expect(contrastRatio('#000000', '#ffffff')).toBeCloseTo(21, 5);
    expect(contrastRatio('#ffffff', '#ffffff')).toBeCloseTo(1, 5);
    expect(contrastRatio('#777777', '#ffffff')).toBeCloseTo(4.48, 2);
  });

  it('does not depend on argument order', () => {
    expect(contrastRatio('#e07a4f', '#15110e')).toBe(contrastRatio('#15110e', '#e07a4f'));
  });

  it('rejects non-hex input', () => {
    expect(() => contrastRatio('red', '#ffffff')).toThrow();
  });
});

describe('theme definitions', () => {
  const camelToKebab = (key: string) =>
    key.replace(/([A-Z])/g, '-$1').replace(/(\d+)/, '-$1').toLowerCase();

  it.each([
    ['dark', darkTheme.colors, themes[0].tokens],
    ['light', lightTheme.colors, themes[1].tokens],
  ] as [string, ThemeColors, Record<string, string>][])(
    '%s theme file mirrors index.css',
    (_name, colors, tokens) => {
      const fromFile = Object.fromEntries(
        Object.entries(colors).map(([key, value]) => [camelToKebab(key), value]),
      );
      expect(fromFile).toEqual(tokens);
    },
  );
});
