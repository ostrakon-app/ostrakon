import {
  breakdownLabel,
  bucketsFromBreakdown,
  buildPunchcardRows,
  defaultVisualization,
  dimensionLabelKey,
  gridFromBreakdown,
  classifyKey,
  pairKey,
  rankExploreKeys,
  unavailableReasons,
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
    expect(visualizationsFor('@country', null)).toEqual(['map', 'bars', 'donut', 'table']);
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

describe('valid views and their reasons (BEC-361)', () => {
  it('offers the line on time keys only, never the punch card', () => {
    expect(visualizationsFor('hour', null)).toEqual(['bars', 'table', 'line']);
    expect(visualizationsFor('weekday', null)).toEqual(['bars', 'donut', 'table', 'line']);
    expect(visualizationsFor('env', null)).toEqual(['bars', 'donut', 'table']);
    expect(visualizationsFor('hour', null)).not.toContain('punch');
  });

  it('offers the donut up to 8 values, and while the cardinality is unknown', () => {
    expect(visualizationsFor('env', null, false, { distinct: 8 })).toContain('donut');
    expect(visualizationsFor('env', null, false, { distinct: 9 })).not.toContain('donut');
    expect(visualizationsFor('env', null, false, { distinct: 3, distinctCapped: true })).not.toContain(
      'donut',
    );
    expect(visualizationsFor('env', null)).toContain('donut');
  });

  it('says why a view is missing', () => {
    expect(unavailableReasons('env', null, false, { distinct: 40 })).toEqual([
      'needsBreakdown',
      'map',
      'line',
      'donut',
    ]);
    expect(unavailableReasons('@country', null, true)).toEqual(['needsBreakdown', 'mapSum', 'line']);
    expect(unavailableReasons('hour', 'env')).toEqual(['breakdown']);
  });
});

describe('sum measure (BEC-312)', () => {
  it('draws the sum of a bucket, not its event count, and ranks by it', () => {
    const buckets = bucketsFromBreakdown(
      [
        { key: 'BEC-1', count: 9, value: 0.5 },
        { key: 'BEC-2', count: 1, value: 2.25 },
      ],
      'ticket',
    );
    expect(buckets).toEqual([
      { label: 'BEC-2', value: 2.25 },
      { label: 'BEC-1', value: 0.5 },
    ]);
  });

  it('folds the sums of the pairs into the grid', () => {
    const grid = gridFromBreakdown(
      [
        { key: 'BEC-1', crossKey: 's1', count: 3, value: 0.5 },
        { key: 'BEC-1', crossKey: null, count: 2, value: 0.25 },
      ],
      'ticket',
      'session',
    );
    expect(grid.counts.get(pairKey('BEC-1', 's1'))).toBe(0.5);
    expect(grid.otherByDimension.get('BEC-1')).toBe(0.25);
    expect(grid.dimension).toEqual([{ label: 'BEC-1', value: 0.75 }]);
  });

  it('formats the punch card cells with the given formatter', () => {
    const rows = buildPunchcardRows(
      [{ key: '1', crossKey: '9', count: 2, value: 1.5 }],
      undefined,
      (value) => `usd ${value}`,
    );
    expect(rows[0].cells[9]).toMatchObject({ value: 1.5, label: 'Mon 09h: usd 1.5' });
  });

  it('drops the map for a sum, which the geo endpoint cannot compute', () => {
    expect(visualizationsFor('@country', null, true)).toEqual(['bars', 'donut', 'table']);
    expect(defaultVisualization('@country', null, true)).toBe('bars');
    expect(visualizationsFor('@country', null)).toContain('map');
  });
});

describe('classifyKey', () => {
  it('types the keys by what the builder can do with them', () => {
    expect(classifyKey('hour')).toBe('time');
    expect(classifyKey('weekday')).toBe('time');
    expect(classifyKey('plan', 'string')).toBe('attribute');
    expect(classifyKey('paid', 'boolean')).toBe('attribute');
    expect(classifyKey('tags', 'array')).toBe('attribute');
    expect(classifyKey('cost', 'number')).toBe('number');
  });

  it('files `_*` keys and time duplicates as technical, whatever their type', () => {
    expect(classifyKey('_source_ip', 'string')).toBe('technical');
    expect(classifyKey('_timestamp', 'string')).toBe('technical');
    expect(classifyKey('_size', 'number')).toBe('technical');
    for (const key of ['ts', 'timestamp', 'time', 'datetime', 'created_at', 'TS', 'Created_At']) {
      expect(classifyKey(key, 'number')).toBe('technical');
    }
    // Only an exact duplicate counts, and `_` must be the prefix.
    expect(classifyKey('timeout', 'number')).toBe('number');
    expect(classifyKey('ts_offset', 'number')).toBe('number');
    expect(classifyKey('user_id_', 'string')).toBe('attribute');
  });

  it('treats a key missing from the schema as an attribute', () => {
    expect(classifyKey('unknown')).toBe('attribute');
  });
});

describe('rankExploreKeys', () => {
  const order = (keys: { key: string }[]) => keys.map((entry) => entry.key);

  it('lists time, attributes, numbers then technical keys', () => {
    const ranked = rankExploreKeys({
      fields: { _ua: 'string', cost: 'number', plan: 'string', ts: 'number' },
    });

    expect(order(ranked)).toEqual(['hour', 'weekday', '@country', 'plan', 'cost', '_ua', 'ts']);
    expect(ranked.map((entry) => entry.group)).toEqual([
      'time',
      'time',
      'attribute',
      'attribute',
      'number',
      'technical',
      'technical',
    ]);
  });

  it('sorts attributes by decreasing coverage, then by name', () => {
    const ranked = rankExploreKeys({
      fields: { b: 'string', a: 'string', c: 'string', d: 'string' },
      stats: { b: { present: 5 }, a: { present: 5 }, c: { present: 9 } },
      totalEvents: 10,
    });

    expect(order(ranked.filter((entry) => entry.group === 'attribute'))).toEqual([
      'c',
      'a',
      'b',
      '@country',
      'd',
    ]);
    expect(ranked.find((entry) => entry.key === 'c')?.coverage).toBe(0.9);
  });

  it('sorts the numbers the same way and the technical keys by name only', () => {
    const ranked = rankExploreKeys({
      fields: { y: 'number', x: 'number', _b: 'string', _a: 'string' },
      stats: { y: { present: 3 }, x: { present: 1 }, _b: { present: 9 }, _a: { present: 1 } },
      totalEvents: 10,
    });

    expect(order(ranked.filter((entry) => entry.group === 'number'))).toEqual(['y', 'x']);
    expect(order(ranked.filter((entry) => entry.group === 'technical'))).toEqual(['_a', '_b']);
  });

  it('keeps the time keys in their natural order', () => {
    expect(order(rankExploreKeys({ fields: {} }).slice(0, 2))).toEqual(['hour', 'weekday']);
  });

  it('leaves the coverage unknown without `present` or without events, and clamps it', () => {
    const ranked = rankExploreKeys({
      fields: { a: 'string', b: 'string' },
      stats: { a: { present: 50 }, b: { distinct: 4, distinctCapped: true } },
      totalEvents: 10,
    });

    expect(ranked.find((entry) => entry.key === 'a')?.coverage).toBe(1);
    expect(ranked.find((entry) => entry.key === 'b')).toMatchObject({
      coverage: undefined,
      distinct: 4,
      distinctCapped: true,
    });
    const empty = rankExploreKeys({ fields: { a: 'string' }, stats: { a: { present: 1 } } });
    expect(empty.find((entry) => entry.key === 'a')?.coverage).toBeUndefined();
  });

  it('keeps the keys outside the schema, once', () => {
    const ranked = rankExploreKeys({
      fields: { plan: 'string' },
      extra: ['gone', 'plan', 'hour'],
    });

    expect(order(ranked).filter((key) => ['gone', 'plan', 'hour'].includes(key))).toEqual([
      'hour',
      'gone',
      'plan',
    ]);
    expect(ranked.find((entry) => entry.key === 'gone')).toMatchObject({
      group: 'attribute',
      type: undefined,
    });
  });
});
