import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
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
