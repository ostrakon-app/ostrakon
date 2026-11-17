import {
  breakdownLabel,
  bucketsFromBreakdown,
  buildPunchcardRows,
  defaultVisualization,
  dimensionLabelKey,
  gridFromBreakdown,
  pairKey,
  visualizationsFor,
} from '../exploreData';

const labels = {
  weekdays: ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'],
  hour: (hour: number) => `${String(hour).padStart(2, '0')}h`,
  country: (code: string) => ({ FR: 'France', DE: 'Germany' })[code] ?? code,
};

describe('breakdownLabel', () => {
  it('formats the hours (0-23) and weekdays (1 = Monday) the server returns', () => {
    expect(breakdownLabel('hour', '9', labels)).toBe('09h');
    expect(breakdownLabel('weekday', '1', labels)).toBe('Mon');
    expect(breakdownLabel('weekday', '7', labels)).toBe('Sun');
  });

  it('resolves country codes to names and keeps other keys as is', () => {
    expect(breakdownLabel('@country', 'FR', labels)).toBe('France');
    expect(breakdownLabel('@country', 'ZZ', labels)).toBe('ZZ');
    expect(breakdownLabel('status', 'ok', labels)).toBe('ok');
  });
});

describe('bucketsFromBreakdown', () => {
  it('sorts metadata values by count then label', () => {
    expect(
      bucketsFromBreakdown(
        [
          { key: 'warn', count: 1 },
          { key: 'ok', count: 2 },
          { key: 'fail', count: 1 },
        ],
        'status',
        labels,
      ),
    ).toEqual([
      { label: 'ok', value: 2 },
      { label: 'fail', value: 1 },
      { label: 'warn', value: 1 },
    ]);
  });

  it('keeps hours and weekdays in natural order, numerically', () => {
    expect(
      bucketsFromBreakdown(
        [
          { key: '18', count: 2 },
          { key: '9', count: 1 },
        ],
        'hour',
        labels,
      ),
    ).toEqual([
      { label: '09h', value: 1 },
      { label: '18h', value: 2 },
    ]);
    expect(
      bucketsFromBreakdown(
        [
          { key: '2', count: 1 },
          { key: '1', count: 2 },
        ],
        'weekday',
        labels,
      ),
    ).toEqual([
      { label: 'Mon', value: 2 },
      { label: 'Tue', value: 1 },
    ]);
  });

  it('aggregates by country name', () => {
    expect(
      bucketsFromBreakdown(
        [
          { key: 'FR', count: 2 },
          { key: 'DE', count: 1 },
        ],
        '@country',
        labels,
      ),
    ).toEqual([
      { label: 'France', value: 2 },
      { label: 'Germany', value: 1 },
    ]);
  });
});

describe('buildPunchcardRows', () => {
  it('builds a Monday-first 24-hour grid from weekday x hour pairs', () => {
    const rows = buildPunchcardRows(
      [
        { key: '1', crossKey: '9', count: 2 },
        { key: '7', crossKey: '23', count: 1 },
      ],
      labels,
    );

    expect(rows).toHaveLength(7);
    expect(rows[0].day).toBe('Mon');
    expect(rows[0].cells[9].value).toBe(2);
    expect(rows[6].day).toBe('Sun');
    expect(rows[6].cells[23].value).toBe(1);
    expect(rows[1].cells[9].value).toBe(0);
  });

  it('uses the provided weekday and hour labels', () => {
    const rows = buildPunchcardRows([{ key: '1', crossKey: '9', count: 1 }], {
      weekdays: ['L', 'M', 'Me', 'J', 'V', 'S', 'D'],
      hour: (hour: number) => `${hour}:00`,
    });

    expect(rows[0].day).toBe('L');
    expect(rows[0].cells[9].label).toBe('L 9:00: 1');
  });
});

describe('gridFromBreakdown', () => {
  const pairs = [
    { key: 'prod', crossKey: 'eu', count: 5 },
    { key: 'prod', crossKey: 'us', count: 2 },
    { key: 'prod', crossKey: null, count: 1 },
    { key: 'dev', crossKey: 'eu', count: 1 },
  ];

  it('folds the pairs into ranked axes and exact cell counts', () => {
    const grid = gridFromBreakdown(pairs, 'env', 'region', labels);

    expect(grid.dimension).toEqual([
      { label: 'prod', value: 8 },
      { label: 'dev', value: 1 },
    ]);
    expect(grid.cross).toEqual([
      { label: 'eu', value: 6 },
      { label: 'us', value: 2 },
    ]);
    expect(grid.counts.get(pairKey('prod', 'eu'))).toBe(5);
    expect(grid.counts.get(pairKey('dev', 'us'))).toBeUndefined();
  });

  it('keeps the cross values beyond the server limit apart', () => {
    const grid = gridFromBreakdown(pairs, 'env', 'region', labels);

    expect(grid.otherByDimension.get('prod')).toBe(1);
    expect(grid.otherByDimension.has('dev')).toBe(false);
  });
});

describe('map visualization options', () => {
  it('offers the map first for the country dimension only', () => {
    expect(visualizationsFor('@country', null)).toEqual(['map', 'bars', 'line', 'donut', 'table']);
    expect(visualizationsFor('hour', null)).not.toContain('map');
    expect(visualizationsFor('env', null)).not.toContain('map');
  });

  it('drops the map when a breakdown is set', () => {
    expect(visualizationsFor('@country', 'env')).toEqual(['heatmap', 'stack']);
  });

  it('defaults to the first option', () => {
    expect(defaultVisualization('@country', null)).toBe('map');
    expect(defaultVisualization('hour', null)).toBe('bars');
    expect(defaultVisualization('@country', 'env')).toBe('heatmap');
  });

  it('labels the country dimension through i18n', () => {
    expect(dimensionLabelKey('@country')).toBe('explore.dimensions.country');
    expect(dimensionLabelKey('env')).toBeNull();
  });
});
