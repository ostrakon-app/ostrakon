import { describe, it, expect, vi, beforeEach } from 'vitest';
import { eventApi } from '../eventApi';
import { httpClient } from '../httpClient';

vi.mock('../httpClient', () => ({
  httpClient: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    patch: vi.fn(),
    delete: vi.fn(),
  },
}));

const mockGet = httpClient.get as ReturnType<typeof vi.fn>;
const mockPost = httpClient.post as ReturnType<typeof vi.fn>;

beforeEach(() => {
  vi.clearAllMocks();
});

describe('eventApi', () => {
  describe('create', () => {
    it('calls POST /triggers/:id/events with metadata', async () => {
      mockPost.mockResolvedValue(undefined);
      await eventApi.create('trig-1', { key: 'value' });

      expect(mockPost).toHaveBeenCalledWith('/triggers/trig-1/events', { metadata: { key: 'value' } });
    });

    it('calls POST without metadata when not provided', async () => {
      mockPost.mockResolvedValue(undefined);
      await eventApi.create('trig-1');

      expect(mockPost).toHaveBeenCalledWith('/triggers/trig-1/events', { metadata: undefined });
    });
  });

  describe('createBatch', () => {
    it('calls POST /triggers/:id/events/batch', async () => {
      mockPost.mockResolvedValue({ accepted: 2, total: 3 });
      const result = await eventApi.createBatch('trig-1', [
        { metadata: { a: 1 } },
        { metadata: { b: 2 } },
        { metadata: { c: 3 } },
      ]);

      expect(mockPost).toHaveBeenCalledWith('/triggers/trig-1/events/batch', {
        events: [{ metadata: { a: 1 } }, { metadata: { b: 2 } }, { metadata: { c: 3 } }],
      });
      expect(result).toEqual({ accepted: 2, total: 3 });
    });
  });

  describe('getStats', () => {
    it('calls GET /triggers/:id/stats with query params', async () => {
      mockGet.mockResolvedValue({
        trigger_id: 'trig-1',
        total: 100,
        from: '2024-01-01',
        to: '2024-01-02',
        buckets: [{ time: '2024-01-01T00:00:00Z', count: 50 }],
      });

      const result = await eventApi.getStats('trig-1', {
        from: '2024-01-01',
        to: '2024-01-02',
        interval: '1h',
      });

      expect(mockGet).toHaveBeenCalledWith(
        '/triggers/trig-1/stats?from=2024-01-01&to=2024-01-02&interval=1h'
      );
      expect(result.total).toBe(100);
      expect(result.buckets[0].count).toBe(50);
    });

    it('calls GET without query params when none provided', async () => {
      mockGet.mockResolvedValue({
        trigger_id: 'trig-1',
        total: 0,
        from: '',
        to: '',
        buckets: [],
      });

      await eventApi.getStats('trig-1');
      expect(mockGet).toHaveBeenCalledWith('/triggers/trig-1/stats');
    });
  });

  describe('getScopedStats', () => {
    const apiResponse = {
      triggers: { 'trig-1': { buckets: [{ time: '2024-01-01T00:00:00Z', count: 3 }] }, 'trig-2': { buckets: [] } },
      skipped_trigger_ids: ['trig-3'],
      truncated: true,
    };

    it('calls GET /stats with the owner scope, by=trigger and the window', async () => {
      mockGet.mockResolvedValue(apiResponse);

      const result = await eventApi.getScopedStats({ owner: 'tenant:acme' }, { from: 'now-24h', interval: '1h' });

      expect(mockGet).toHaveBeenCalledWith('/stats?owner=tenant%3Aacme&by=trigger&from=now-24h&interval=1h');
      expect(result).toEqual({
        triggers: { 'trig-1': [{ time: '2024-01-01T00:00:00Z', count: 3 }], 'trig-2': [] },
        skippedTriggerIds: ['trig-3'],
        truncated: true,
      });
    });

    it.each([
      [{ scope: 'all' as const }, 'scope=all'],
      [{ groupId: 'g-1' }, 'group_id=g-1'],
      [{ triggerIds: ['a', 'b'] }, 'trigger_ids=a%2Cb'],
    ])('sends exactly one scope selector (%j)', async (scope, expected) => {
      mockGet.mockResolvedValue({ triggers: {}, skipped_trigger_ids: [], truncated: false });

      await eventApi.getScopedStats(scope);

      expect(mockGet).toHaveBeenCalledWith(`/stats?${expected}&by=trigger`);
    });
  });

  describe('getScopedEvents', () => {
    const apiResponse = {
      events: [{ time: '2024-01-01T00:00:00Z', trigger_id: 'trig-1', metadata: { a: 1 } }],
      next_cursor: '2024-01-01T00:00:00Z|48213',
      has_more: true,
      skipped_trigger_ids: ['trig-9'],
      truncated: true,
    };

    it('calls GET /events with the scope, window and the cursor verbatim', async () => {
      mockGet.mockResolvedValue(apiResponse);

      const result = await eventApi.getScopedEvents(
        { groupId: 'g-1' },
        { from: 'now-24h', sort: 'desc', limit: 100, cursor: '2024-01-02T00:00:00Z|7', filter: '{"a":1}' },
      );

      expect(mockGet).toHaveBeenCalledWith(
        '/events?group_id=g-1&from=now-24h&filter=%7B%22a%22%3A1%7D&sort=desc&limit=100&cursor=2024-01-02T00%3A00%3A00Z%7C7',
      );
      expect(result).toEqual({
        events: [{ time: '2024-01-01T00:00:00Z', triggerId: 'trig-1', metadata: { a: 1 } }],
        nextCursor: '2024-01-01T00:00:00Z|48213',
        hasMore: true,
        skippedTriggerIds: ['trig-9'],
        truncated: true,
      });
    });

    it.each([
      [{ owner: 'personal' }, 'owner=personal'],
      [{ scope: 'all' as const }, 'scope=all'],
      [{ triggerIds: ['a', 'b'] }, 'trigger_ids=a%2Cb'],
    ])('sends exactly one scope selector (%j)', async (scope, expected) => {
      mockGet.mockResolvedValue({ events: [], has_more: false, skipped_trigger_ids: null, truncated: false });

      const result = await eventApi.getScopedEvents(scope);

      expect(mockGet).toHaveBeenCalledWith(`/events?${expected}`);
      expect(result.nextCursor).toBeNull();
      expect(result.skippedTriggerIds).toEqual([]);
    });
  });

  describe('getScopedMetadataSchema', () => {
    it('calls GET /events/schema and maps the response', async () => {
      mockGet.mockResolvedValue({
        fields: { source: 'string' },
        total_events_analyzed: 12,
        skipped_trigger_ids: [],
        truncated: true,
      });

      const result = await eventApi.getScopedMetadataSchema({ scope: 'all' });

      expect(mockGet).toHaveBeenCalledWith('/events/schema?scope=all');
      expect(result).toEqual({
        fields: { source: 'string' },
        totalEventsAnalyzed: 12,
        skippedTriggerIds: [],
        stats: {},
        truncated: true,
      });
    });

    it('maps field_stats to camelCase stats', async () => {
      mockGet.mockResolvedValue({
        fields: { source: 'string' },
        field_stats: { source: { present: 8, distinct: 3, distinct_capped: true } },
        total_events_analyzed: 12,
        skipped_trigger_ids: [],
        truncated: false,
      });

      const result = await eventApi.getScopedMetadataSchema({ scope: 'all' });

      expect(result.stats).toEqual({
        source: { present: 8, distinct: 3, distinctCapped: true },
      });
    });
  });

  describe('getScopedMetadataFacets', () => {
    it('calls GET /events/facets with the scope and params and maps the response', async () => {
      mockGet.mockResolvedValue({
        field: 'source',
        total_events: 10,
        present: 8,
        top: [{ value: 'cron', count: 5 }],
        min: 1,
        max: 9,
        skipped_trigger_ids: ['t2'],
        truncated: false,
      });

      const result = await eventApi.getScopedMetadataFacets(
        { triggerIds: ['t1', 't2'] },
        { field: 'source', from: 'now-24h', limit: 0 },
      );

      expect(mockGet).toHaveBeenCalledWith(
        '/events/facets?trigger_ids=t1%2Ct2&field=source&from=now-24h&limit=0',
      );
      expect(result).toEqual({
        field: 'source',
        totalEvents: 10,
        present: 8,
        top: [{ value: 'cron', count: 5 }],
        min: 1,
        max: 9,
        skippedTriggerIds: ['t2'],
        truncated: false,
      });
    });

    it('maps absent min and max to null', async () => {
      mockGet.mockResolvedValue({
        field: 'source',
        total_events: 0,
        present: 0,
        top: [],
        skipped_trigger_ids: [],
        truncated: false,
      });

      const result = await eventApi.getScopedMetadataFacets({ owner: 'personal' }, { field: 'source' });

      expect(result.min).toBeNull();
      expect(result.max).toBeNull();
    });
  });

  describe('getScopedBreakdown', () => {
    it('calls GET /events/breakdown with the scope and params and maps the response', async () => {
      mockGet.mockResolvedValue({
        dimension: 'weekday',
        cross: 'hour',
        total: 0,
        buckets: [],
        pairs: [
          { key: '1', cross_key: '9', count: 4 },
          { key: '1', cross_key: null, count: 2 },
        ],
        skipped_trigger_ids: ['t3'],
        truncated: false,
      });

      const result = await eventApi.getScopedBreakdown(
        { groupId: 'g1' },
        { dimension: 'weekday', cross: 'hour', tz: 'Europe/Paris', from: 'now-168h', limit: 12 },
      );

      expect(mockGet).toHaveBeenCalledWith(
        '/events/breakdown?group_id=g1&dimension=weekday&cross=hour&tz=Europe%2FParis&from=now-168h&limit=12',
      );
      expect(result).toEqual({
        dimension: 'weekday',
        cross: 'hour',
        measure: 'count',
        total: 0,
        buckets: [],
        pairs: [
          { key: '1', crossKey: '9', count: 4 },
          { key: '1', crossKey: null, count: 2 },
        ],
        skippedTriggerIds: ['t3'],
        truncated: false,
      });
    });

    it('sends the measure and maps the sums (BEC-312)', async () => {
      mockGet.mockResolvedValue({
        dimension: 'ticket',
        measure: 'sum:cost_usd',
        total: 5,
        total_value: 1.75,
        buckets: [{ key: 'BEC-1', count: 3, value: 1.25 }],
        pairs: [{ key: 'BEC-1', cross_key: 's1', count: 2, value: 0.5 }],
        skipped_trigger_ids: [],
        truncated: false,
      });

      const result = await eventApi.getScopedBreakdown(
        { triggerIds: ['t1'] },
        { dimension: 'ticket', cross: 'team_session', measure: 'sum:cost_usd' },
      );

      expect(mockGet).toHaveBeenCalledWith(
        '/events/breakdown?trigger_ids=t1&dimension=ticket&cross=team_session&measure=sum%3Acost_usd',
      );
      expect(result.measure).toBe('sum:cost_usd');
      expect(result.totalValue).toBe(1.75);
      expect(result.buckets).toEqual([{ key: 'BEC-1', count: 3, value: 1.25 }]);
      expect(result.pairs).toEqual([{ key: 'BEC-1', crossKey: 's1', count: 2, value: 0.5 }]);
    });

    it('sends no measure for a count and keeps the counts as they are', async () => {
      mockGet.mockResolvedValue({
        dimension: 'page',
        total: 3,
        buckets: [{ key: '/home', count: 3 }],
        pairs: null,
        skipped_trigger_ids: null,
        truncated: false,
      });

      const result = await eventApi.getScopedBreakdown({ triggerIds: ['t1'] }, { dimension: 'page' });

      expect(mockGet).toHaveBeenCalledWith('/events/breakdown?trigger_ids=t1&dimension=page');
      expect(result.measure).toBe('count');
      expect(result.totalValue).toBeUndefined();
      expect(result.buckets[0]).not.toHaveProperty('value');
    });

    it('maps null lists and a missing cross', async () => {
      mockGet.mockResolvedValue({
        dimension: 'page',
        total: 3,
        buckets: [{ key: '/home', count: 3 }],
        pairs: null,
        skipped_trigger_ids: null,
        truncated: true,
      });

      const result = await eventApi.getScopedBreakdown({ triggerIds: ['t1'] }, { dimension: 'page' });

      expect(mockGet).toHaveBeenCalledWith('/events/breakdown?trigger_ids=t1&dimension=page');
      expect(result.cross).toBeNull();
      expect(result.pairs).toEqual([]);
      expect(result.skippedTriggerIds).toEqual([]);
      expect(result.truncated).toBe(true);
    });
  });

  describe('getEvents', () => {
    it('calls GET /triggers/:id/events with params', async () => {
      mockGet.mockResolvedValue({
        trigger_id: 'trig-1',
        events: [{ time: '2024-01-01T00:00:00Z', trigger_id: 'trig-1', metadata: {} }],
        next_cursor: 'cursor-1',
        has_more: true,
      });

      const result = await eventApi.getEvents('trig-1', { limit: 10, cursor: 'abc' });

      expect(mockGet).toHaveBeenCalledWith(
        expect.stringContaining('/triggers/trig-1/events?limit=10&cursor=abc')
      );
      expect(result.hasMore).toBe(true);
      expect(result.events[0].triggerId).toBe('trig-1');
    });
  });

  describe('getMetadataSchema', () => {
    it('calls GET /triggers/:id/metadata and maps response', async () => {
      mockGet.mockResolvedValue({
        trigger_id: 'trig-1',
        fields: { user_agent: 'string', count: 'number' },
        total_events_analyzed: 150,
      });

      const result = await eventApi.getMetadataSchema('trig-1');

      expect(mockGet).toHaveBeenCalledWith('/triggers/trig-1/metadata');
      expect(result.triggerId).toBe('trig-1');
      expect(result.totalEventsAnalyzed).toBe(150);
      expect(result.stats).toEqual({});
    });

    it('maps field_stats to camelCase stats', async () => {
      mockGet.mockResolvedValue({
        trigger_id: 'trig-1',
        fields: { plan: 'string' },
        field_stats: { plan: { present: 12, distinct: 1000, distinct_capped: true } },
        total_events_analyzed: 150,
      });

      const result = await eventApi.getMetadataSchema('trig-1');

      expect(result.stats).toEqual({ plan: { present: 12, distinct: 1000, distinctCapped: true } });
    });
  });

  describe('getGeo', () => {
    it('calls GET /triggers/:id/geo with the range and filter', async () => {
      mockGet.mockResolvedValue({
        trigger_id: 'trig-1',
        countries: { FR: 3 },
        cities: [{ name: 'Rennes', lat: 48.1, lon: -1.6, count: 2 }],
      });

      const result = await eventApi.getGeo('trig-1', { from: 'now-24h', filter: '{"a":1}' });

      expect(mockGet).toHaveBeenCalledWith(
        '/triggers/trig-1/geo?from=now-24h&filter=%7B%22a%22%3A1%7D',
      );
      expect(result.countries).toEqual({ FR: 3 });
      expect(result.cities[0]).toEqual({ name: 'Rennes', lat: 48.1, lon: -1.6, count: 2 });
    });
  });

  describe('getMetadataFacets', () => {
    it('calls GET /triggers/:id/metadata/facets with query params and maps response', async () => {
      mockGet.mockResolvedValue({
        trigger_id: 'trig-1',
        field: 'country',
        total_events: 120,
        present: 100,
        top: [{ value: 'FR', count: 60 }],
        min: 1,
        max: 9,
      });

      const result = await eventApi.getMetadataFacets('trig-1', {
        field: 'country',
        from: 'now-24h',
        filter: '{"page":"/home"}',
        limit: 5,
      });

      expect(mockGet).toHaveBeenCalledWith(
        '/triggers/trig-1/metadata/facets?field=country&from=now-24h&filter=%7B%22page%22%3A%22%2Fhome%22%7D&limit=5'
      );
      expect(result).toEqual({
        triggerId: 'trig-1',
        field: 'country',
        totalEvents: 120,
        present: 100,
        top: [{ value: 'FR', count: 60 }],
        min: 1,
        max: 9,
      });
    });

    it('maps absent min/max to null', async () => {
      mockGet.mockResolvedValue({
        trigger_id: 'trig-1',
        field: 'country',
        total_events: 0,
        present: 0,
        top: [],
      });

      const result = await eventApi.getMetadataFacets('trig-1', { field: 'country' });

      expect(result.min).toBeNull();
      expect(result.max).toBeNull();
    });
  });
});

describe('eventApi.exportEventsCsv', () => {
  it('downloads through the authenticated client with range and filter', async () => {
    const getBlob = vi.fn().mockResolvedValue({ blob: new Blob(['x']), filename: 'f.csv' });
    (httpClient as unknown as { getBlob: unknown }).getBlob = getBlob;

    const result = await eventApi.exportEventsCsv('trig-1', {
      from: 'now-24h',
      to: 'now',
      filter: '{"a":1}',
    });

    expect(getBlob).toHaveBeenCalledWith(
      '/triggers/trig-1/events/export?from=now-24h&to=now&filter=%7B%22a%22%3A1%7D',
    );
    expect(result.filename).toBe('f.csv');
  });
});
