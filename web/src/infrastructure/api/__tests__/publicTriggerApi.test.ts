import { describe, it, expect, vi, beforeEach } from 'vitest';
import { httpClient } from '../httpClient';
import { publicTriggerApi } from '../publicTriggerApi';

vi.mock('../httpClient', () => ({
  httpClient: { get: vi.fn(), post: vi.fn() },
}));

const mockGet = httpClient.get as ReturnType<typeof vi.fn>;

beforeEach(() => {
  vi.clearAllMocks();
});

describe('publicTriggerApi public panes', () => {
  it('lists the public panes of a trigger without a session', async () => {
    mockGet.mockResolvedValue([
      {
        id: 'pane-1',
        name: 'By env',
        config: { viz: 'bars', dimension: 'env', interval: '1h', range: '7d' },
        position: 0,
        width: 'full',
      },
    ]);

    const panes = await publicTriggerApi.getPanes('trigger-1');

    expect(mockGet).toHaveBeenCalledWith('/public/triggers/trigger-1/panes', true);
    expect(panes).toEqual([
      {
        id: 'pane-1',
        name: 'By env',
        config: {
          viz: 'bars',
          dimension: 'env',
          cross: undefined,
          filters: undefined,
          interval: '1h',
          range: '7d',
          measure: undefined,
        },
        position: 0,
        width: 'full',
      },
    ]);
  });

  it('reads the data of a public pane with only the window and the zone, without a session', async () => {
    mockGet.mockResolvedValue({
      dimension: 'env',
      total: 3,
      buckets: [{ key: 'prod', count: 3 }],
      pairs: null,
      skipped_trigger_ids: null,
      truncated: false,
    });

    const data = await publicTriggerApi.getPaneData('pane-1', {
      from: 'now-168h',
      tz: 'Europe/Paris',
    });

    expect(mockGet).toHaveBeenCalledWith(
      '/public/panes/pane-1/data?from=now-168h&tz=Europe%2FParis',
      true,
    );
    expect(data.total).toBe(3);
    expect(data.buckets).toEqual([{ key: 'prod', count: 3 }]);
  });

  it('reads the geo of a public trigger without a session', async () => {
    mockGet.mockResolvedValue({ countries: { FR: 2 }, cities: [] });

    const geo = await publicTriggerApi.getGeo('trigger-1', { from: 'now-24h', filter: '{"a":1}' });

    expect(mockGet).toHaveBeenCalledWith(
      '/public/triggers/trigger-1/geo?from=now-24h&filter=%7B%22a%22%3A1%7D',
      true,
    );
    expect(geo.countries).toEqual({ FR: 2 });
  });
});
