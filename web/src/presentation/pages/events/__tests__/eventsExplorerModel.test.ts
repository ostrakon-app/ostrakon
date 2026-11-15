import { TriggerEvent } from '@/domain/entities/Event';
import {
  allowedIntervals,
  buildEventsCsv,
  collectEventFields,
  computeFieldFacets,
  computeNumericRange,
  computeTableFields,
  mergeMetadataSchemas,
  mergeStats,
  minIntervalForRange,
  resolveInterval,
  sortEventsByTimeDesc,
} from '../eventsExplorerModel';

const event = (
  time: string,
  triggerId: string,
  metadata: Record<string, unknown>,
): TriggerEvent => ({ time, triggerId, metadata });

describe('mergeMetadataSchemas', () => {
  it('unions fields, keeps the first type seen and sums analyzed events', () => {
    const merged = mergeMetadataSchemas([
      { fields: { source: 'string', count: 'number' }, totalEventsAnalyzed: 10 },
      { fields: { source: 'number', flag: 'boolean' }, totalEventsAnalyzed: 5 },
      undefined,
    ]);

    expect(merged.fields).toEqual({
      source: 'string',
      count: 'number',
      flag: 'boolean',
    });
    expect(merged.totalEventsAnalyzed).toBe(15);
  });

  it('returns an empty schema when nothing was analyzed', () => {
    expect(mergeMetadataSchemas([undefined, undefined])).toEqual({
      fields: {},
      totalEventsAnalyzed: 0,
    });
  });
});

describe('mergeStats', () => {
  it('sums buckets with the same timestamp and sorts them ascending', () => {
    const merged = mergeStats([
      {
        triggerId: 'a',
        total: 3,
        from: 'from',
        to: 'to',
        buckets: [
          { time: '2026-01-01T01:00:00Z', count: 2 },
          { time: '2026-01-01T00:00:00Z', count: 1 },
        ],
      },
      {
        triggerId: 'b',
        total: 4,
        from: 'from',
        to: 'to',
        buckets: [
          { time: '2026-01-01T00:00:00Z', count: 3 },
          { time: '2026-01-01T02:00:00Z', count: 1 },
        ],
      },
      undefined,
    ]);

    expect(merged.total).toBe(7);
    expect(merged.buckets).toEqual([
      { time: '2026-01-01T00:00:00Z', count: 4 },
      { time: '2026-01-01T01:00:00Z', count: 2 },
      { time: '2026-01-01T02:00:00Z', count: 1 },
    ]);
  });
});

describe('computeFieldFacets', () => {
  it('counts values, sorts by count and respects the limit', () => {
    const events = [
      event('2026-01-01T00:00:00Z', 'a', { source: 'cron' }),
      event('2026-01-01T00:00:01Z', 'a', { source: 'cron' }),
      event('2026-01-01T00:00:02Z', 'a', { source: 'api' }),
      event('2026-01-01T00:00:03Z', 'a', { source: 'webhook' }),
      event('2026-01-01T00:00:04Z', 'a', { source: 'webhook' }),
      event('2026-01-01T00:00:05Z', 'a', { other: 'x' }),
    ];

    expect(computeFieldFacets(events, 'source')).toEqual([
      { value: 'cron', label: 'cron', count: 2 },
      { value: 'webhook', label: 'webhook', count: 2 },
      { value: 'api', label: 'api', count: 1 },
    ]);
    expect(computeFieldFacets(events, 'source', 1)).toHaveLength(1);
  });

  it('returns no facets for an absent field', () => {
    expect(computeFieldFacets([event('2026-01-01T00:00:00Z', 'a', {})], 'missing')).toEqual([]);
  });

  it('skips values the API cannot match with an exact JSON filter', () => {
    const events = [
      event('2026-01-01T00:00:00Z', 'a', { payload: { ok: true } }),
      event('2026-01-01T00:00:01Z', 'a', { payload: ['a'] }),
      event('2026-01-01T00:00:02Z', 'a', { payload: null }),
      event('2026-01-01T00:00:02Z', 'a', { payload: undefined }),
      event('2026-01-01T00:00:03Z', 'a', { payload: 'kept' }),
    ];

    expect(computeFieldFacets(events, 'payload')).toEqual([
      { value: 'kept', label: 'kept', count: 1 },
    ]);
  });
});

describe('computeNumericRange', () => {
  it('ignores non numeric values', () => {
    const events = [
      event('2026-01-01T00:00:00Z', 'a', { latency: 12 }),
      event('2026-01-01T00:00:01Z', 'a', { latency: '99' }),
      event('2026-01-01T00:00:02Z', 'a', { latency: 42 }),
    ];

    expect(computeNumericRange(events, 'latency')).toEqual({ min: 12, max: 42 });
    expect(computeNumericRange(events, 'missing')).toBeNull();
  });
});

describe('sortEventsByTimeDesc', () => {
  it('sorts newest first without mutating the input', () => {
    const events = [
      event('2026-01-01T00:00:00Z', 'a', {}),
      event('2026-01-01T00:00:02Z', 'a', {}),
      event('2026-01-01T00:00:01Z', 'a', {}),
    ];

    const sorted = sortEventsByTimeDesc(events);

    expect(sorted.map((entry) => entry.time)).toEqual([
      '2026-01-01T00:00:02Z',
      '2026-01-01T00:00:01Z',
      '2026-01-01T00:00:00Z',
    ]);
    expect(events[0].time).toBe('2026-01-01T00:00:00Z');
  });
});

describe('collectEventFields', () => {
  it('returns the sorted union of metadata keys', () => {
    const events = [
      event('2026-01-01T00:00:00Z', 'a', { source: 'cron', count: 1 }),
      event('2026-01-01T00:00:01Z', 'a', { source: 'api', flag: true }),
    ];

    expect(collectEventFields(events)).toEqual(['count', 'flag', 'source']);
  });
});

describe('computeTableFields', () => {
  it('prefers schema fields, caps at four columns and falls back to loaded events', () => {
    expect(
      computeTableFields(['a', 'b', 'c', 'd', 'e'], [event('2026-01-01T00:00:00Z', 'a', {})]),
    ).toEqual(['a', 'b', 'c', 'd']);

    expect(
      computeTableFields(
        [],
        [
          event('2026-01-01T00:00:00Z', 'a', { zeta: 1, alpha: 2 }),
          event('2026-01-01T00:00:01Z', 'a', { beta: 3 }),
        ],
      ),
    ).toEqual(['alpha', 'beta', 'zeta']);
  });
});

describe('buildEventsCsv', () => {
  it('builds a header from the union of fields and escapes every cell', () => {
    const events = [
      event('2026-01-01T00:00:00Z', 'a', {
        source: 'cron, "nightly"',
        payload: { ok: true },
      }),
      event('2026-01-01T00:00:01Z', 'b', { source: 'api' }),
    ];

    const csv = buildEventsCsv(events, { a: 'Nightly', b: 'API' });
    const lines = csv.split('\n');

    expect(lines[0]).toBe('"time","trigger_id","trigger_name","payload","source"');
    expect(lines[1]).toBe(
      '"2026-01-01T00:00:00Z","a","Nightly","{""ok"":true}","cron, ""nightly"""',
    );
    expect(lines[2]).toBe('"2026-01-01T00:00:01Z","b","API","","api"');
  });

  it.each(['=1+1', '+1', '-1', '@SUM(A1)', '\tpayload', '\rpayload'])(
    'neutralises spreadsheet formula injection for %j',
    (value) => {
      const csv = buildEventsCsv([event('2026-01-01T00:00:00Z', 'a', { source: value })], {
        a: 'A',
      });

      expect(csv.split('\n')[1]).toContain(`"'${value}"`);
    },
  );
});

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
