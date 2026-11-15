import { allowedIntervals, minIntervalForRange, resolveInterval } from '../config';

describe('stats interval clamping', () => {
  it('derives the minimum interval from the range', () => {
    expect(minIntervalForRange('1h')).toBe('1m');
    expect(minIntervalForRange('30d')).toBe('6h');
    expect(minIntervalForRange('1y')).toBe('7d');
    expect(
      minIntervalForRange('custom', {
        from: new Date('2026-01-01T00:00:00Z'),
        to: new Date('2026-01-02T00:00:00Z'),
      }),
    ).toBe('1h');
  });

  it('only allows intervals at or above the minimum', () => {
    expect(allowedIntervals('7d')).toEqual(['7d', '30d']);
    expect(allowedIntervals('1h')).toEqual(['1h', '6h', '12h', '1d', '7d', '30d']);
  });

  it('clamps a too-small requested interval to the range minimum', () => {
    expect(resolveInterval('1m', '7d')).toBe('7d');
    expect(resolveInterval('30d', '7d')).toBe('30d');
    expect(resolveInterval('nope', '1h')).toBe('1h');
  });
});
