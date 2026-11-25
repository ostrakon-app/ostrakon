import { mapColorToClasses as mapPublicColorToClasses } from '@/domain/models/publicTriggerModel';
import { mapColorToClasses } from '@/domain/models/triggerModel';
import { AVAILABLE_COLORS } from '../../constants/config';
import { pickerHexFor, resolveChartColor, resolveChartToken } from '../chartColor';

describe('resolveChartColor', () => {
  it.each([
    ['#ef4444', 1],
    ['#f59e0b', 2],
    ['#3b82f6', 3],
    ['#a855f7', 4],
    ['#22c55e', 6],
  ])('maps the stored hex %s to chart-%i', (hex, token) => {
    const color = resolveChartColor(hex);
    expect(color.token).toBe(token);
    expect(color.cssVar).toBe(`var(--color-chart-${token})`);
    expect(color.textClass).toBe(`text-chart-${token}-text`);
    expect(color.bgClass).toBe(`bg-chart-${token}/10`);
    expect(color.tileTextClass).toBe(`text-chart-${token}-fg`);
    expect(color.fillClass).toBe(`bg-chart-${token}`);
  });

  it('is case and whitespace insensitive on known hexes', () => {
    expect(resolveChartToken(' #EF4444 ')).toBe(1);
  });

  it('maps an unknown hex to the nearest token', () => {
    expect(resolveChartToken('#ff0000')).toBe(1);
    expect(resolveChartToken('#6366f1')).toBe(3);
    expect(resolveChartToken('#0891b2')).toBe(6);
    expect(resolveChartToken('#f5f0e0')).toBe(5);
    expect(resolveChartToken('#f00')).toBe(1);
  });

  it.each([null, undefined, '', 'red', '#12', 'not-a-color'])('falls back to chart-3 for %s', (value) => {
    expect(resolveChartToken(value)).toBe(3);
  });

  it('gives every offered picker colour its own token', () => {
    const tokens = AVAILABLE_COLORS.map((c) => resolveChartToken(c.hex));
    expect(new Set(tokens).size).toBe(AVAILABLE_COLORS.length);
  });

  it('gives the same colour to the badge, stroke and picker of one object', () => {
    for (const hex of [...AVAILABLE_COLORS.map((c) => c.hex), '#6366f1', '#000000', '', null]) {
      const central = resolveChartColor(hex);
      for (const mapped of [mapColorToClasses(hex), mapPublicColorToClasses(hex)]) {
        expect(mapped.color).toBe(central.textClass);
        expect(mapped.bg).toBe(central.bgClass);
        expect(mapped.stroke).toBe(central.cssVar);
      }
    }
  });
});

describe('pickerHexFor', () => {
  it('highlights the historic hex of the token a stored colour maps to', () => {
    expect(pickerHexFor('#ef4444')).toBe('#ef4444');
    expect(pickerHexFor('#ff0000')).toBe('#ef4444');
    expect(pickerHexFor('#6366f1')).toBe('#3b82f6');
  });

  it('highlights nothing without a colour, or for a token the picker does not offer', () => {
    expect(pickerHexFor(null)).toBeNull();
    expect(pickerHexFor('')).toBeNull();
    expect(pickerHexFor('#f5f0e0')).toBeNull();
  });
});
