import {
  parsePageRange,
  pageRangeLabel,
  pageRangeWindow,
  validateCustomRange,
  writePageRange,
} from '../pageRange';

const parse = (query: string) => parsePageRange(new URLSearchParams(query));

describe('parsePageRange', () => {
  it('defaults to 24h', () => {
    expect(parse('')).toEqual({ timeRange: '24h', customRange: null });
  });

  it.each(['1h', '24h', '7d', '30d'])('reads the %s preset', (preset) => {
    expect(parse(`range=${preset}`).timeRange).toBe(preset);
  });

  it('falls back to the default for a range the picker does not offer', () => {
    expect(parse('range=90d').timeRange).toBe('24h');
    expect(parse('range=custom').timeRange).toBe('24h');
  });

  it('reads a custom window with inclusive days', () => {
    const range = parse('from=2026-01-01&to=2026-01-10');
    expect(range.timeRange).toBe('custom');
    expect(range.customRange?.from).toEqual(new Date(2026, 0, 1));
    expect(range.customRange?.to).toEqual(new Date(2026, 0, 10, 23, 59, 59, 999));
  });

  it('falls back to the default for an unreadable, reversed or too long window', () => {
    expect(parse('from=nope&to=2026-01-10').timeRange).toBe('24h');
    expect(parse('from=2026-01-10&to=2026-01-01').timeRange).toBe('24h');
    expect(parse('from=2026-01-01&to=2026-03-01').timeRange).toBe('24h');
  });
});

describe('validateCustomRange', () => {
  it('accepts 30 inclusive days and refuses 31', () => {
    expect(validateCustomRange('2026-01-01', '2026-01-30')).toBeNull();
    expect(validateCustomRange('2026-01-01', '2026-01-31')).toBe('tooLong');
  });

  it('reports a bad order and a bad date', () => {
    expect(validateCustomRange('2026-01-05', '2026-01-01')).toBe('order');
    expect(validateCustomRange('', '2026-01-01')).toBe('invalid');
  });
});

describe('writePageRange', () => {
  it('keeps the other params and leaves the default preset out of the URL', () => {
    const next = writePageRange(new URLSearchParams('tab=overview&range=7d'), {
      timeRange: '24h',
      customRange: null,
    });
    expect(next.toString()).toBe('tab=overview');
  });

  it('round-trips a preset and a custom window', () => {
    const preset = writePageRange(new URLSearchParams(), { timeRange: '30d', customRange: null });
    expect(parsePageRange(preset).timeRange).toBe('30d');

    const custom = parse('from=2026-01-01&to=2026-01-10');
    const written = writePageRange(new URLSearchParams('range=7d'), custom);
    expect(written.get('range')).toBeNull();
    expect(parsePageRange(written)).toEqual(custom);
  });
});

describe('pageRangeWindow / pageRangeLabel', () => {
  it('maps a preset to a relative from', () => {
    expect(pageRangeWindow({ timeRange: '7d', customRange: null })).toEqual({ from: 'now-168h' });
    expect(pageRangeLabel({ timeRange: '7d', customRange: null })).toBe('7d');
  });

  it('maps a custom window to an absolute from and to', () => {
    const range = parse('from=2026-01-01&to=2026-01-10');
    const window = pageRangeWindow(range);
    expect(window.from).toBe(range.customRange?.from.toISOString());
    expect(window.to).toBe(range.customRange?.to.toISOString());
    expect(pageRangeLabel(range)).toBe('2026-01-01 - 2026-01-10');
  });
});
