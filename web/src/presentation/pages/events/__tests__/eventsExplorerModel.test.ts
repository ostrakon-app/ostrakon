import { TriggerEvent } from '@/domain/entities/Event';
import {
  buildEventsCsv,
  collectEventFields,
  facetCoveragePercent,
  computeTableFields,
} from '../eventsExplorerModel';

const event = (
  time: string,
  triggerId: string,
  metadata: Record<string, unknown>,
): TriggerEvent => ({ time, triggerId, metadata });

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

describe('facetCoveragePercent', () => {
  it('rounds the share and guards an empty range', () => {
    expect(facetCoveragePercent(1, 3)).toBe(33);
    expect(facetCoveragePercent(0, 0)).toBe(0);
  });
});
