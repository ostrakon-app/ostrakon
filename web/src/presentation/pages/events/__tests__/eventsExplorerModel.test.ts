import { MetadataFacets, TriggerEvent } from '@/domain/entities/Event';
import {
  buildEventsCsv,
  collectEventFields,
  facetCoveragePercent,
  computeTableFields,
  mergeMetadataFacets,
  mergeMetadataSchemas,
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

  it('keeps a field named after an inherited object property', () => {
    const merged = mergeMetadataSchemas([
      { fields: { constructor: 'string' as const }, totalEventsAnalyzed: 1 },
    ]);

    expect(Object.hasOwn(merged.fields, 'constructor')).toBe(true);
    expect(merged.fields.constructor).toBe('string');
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

const facets = (partial: Partial<MetadataFacets>): MetadataFacets => ({
  triggerId: 't',
  field: 'source',
  totalEvents: 0,
  present: 0,
  top: [],
  min: null,
  max: null,
  ...partial,
});

describe('mergeMetadataFacets', () => {
  it('sums totals and counts across triggers and sorts by count', () => {
    const merged = mergeMetadataFacets([
      facets({
        totalEvents: 100,
        present: 80,
        top: [
          { value: 'cron', count: 50 },
          { value: 'api', count: 30 },
        ],
      }),
      facets({
        totalEvents: 20,
        present: 20,
        top: [
          { value: 'api', count: 15 },
          { value: 'webhook', count: 5 },
        ],
      }),
      undefined,
    ]);

    expect(merged.totalEvents).toBe(120);
    expect(merged.present).toBe(100);
    expect(merged.top).toEqual([
      { value: 'cron', label: 'cron', count: 50 },
      { value: 'api', label: 'api', count: 45 },
      { value: 'webhook', label: 'webhook', count: 5 },
    ]);
  });

  it('keeps 1, "1" and true apart and respects the limit', () => {
    const merged = mergeMetadataFacets(
      [
        facets({
          top: [
            { value: 1, count: 3 },
            { value: '1', count: 2 },
            { value: true, count: 1 },
          ],
        }),
      ],
      2,
    );

    expect(merged.top.map((facet) => facet.value)).toEqual([1, '1']);
  });

  it('takes the exact min and max over triggers, ignoring triggers without numbers', () => {
    const merged = mergeMetadataFacets([
      facets({ min: 4, max: 10 }),
      facets({ min: null, max: null }),
      facets({ min: -2, max: 7 }),
    ]);

    expect(merged.min).toBe(-2);
    expect(merged.max).toBe(10);
    expect(mergeMetadataFacets([facets({})]).min).toBeNull();
  });
});

describe('facetCoveragePercent', () => {
  it('rounds the share and guards an empty range', () => {
    expect(facetCoveragePercent(1, 3)).toBe(33);
    expect(facetCoveragePercent(0, 0)).toBe(0);
  });
});
