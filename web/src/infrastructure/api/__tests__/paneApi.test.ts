import { describe, it, expect, vi, beforeEach } from 'vitest';
import { httpClient } from '../httpClient';
import { paneApi } from '../paneApi';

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
const mockPut = httpClient.put as ReturnType<typeof vi.fn>;
const mockPatch = httpClient.patch as ReturnType<typeof vi.fn>;
const mockDelete = httpClient.delete as ReturnType<typeof vi.fn>;

const apiPane = {
  id: 'pane-1',
  account_id: 'acc-1',
  scope_type: 'trigger' as const,
  scope_id: 'trig-1',
  name: 'Hourly activity',
  config: {
    viz: 'bars' as const,
    dimension: 'hour',
    range: '24h' as const,
    interval: '1h' as const,
  },
  position: 2,
  width: 'full' as const,
  public: true,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-02T00:00:00Z',
};

const domainPane = {
  id: 'pane-1',
  accountId: 'acc-1',
  scopeType: 'trigger',
  scopeId: 'trig-1',
  name: 'Hourly activity',
  config: {
    viz: 'bars',
    dimension: 'hour',
    cross: undefined,
    filters: undefined,
    range: '24h',
    interval: '1h',
  },
  position: 2,
  width: 'full',
  public: true,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-02T00:00:00Z',
};

beforeEach(() => {
  vi.clearAllMocks();
});

describe('paneApi', () => {
  it('lists trigger panes and maps snake_case to camelCase', async () => {
    mockGet.mockResolvedValue([apiPane]);

    const result = await paneApi.listByTrigger('trig-1');

    expect(mockGet).toHaveBeenCalledWith('/triggers/trig-1/panes');
    expect(result).toEqual([domainPane]);
  });

  it('lists group panes', async () => {
    mockGet.mockResolvedValue([{ ...apiPane, scope_type: 'group', scope_id: 'group-1' }]);

    const result = await paneApi.listByGroup('group-1');

    expect(mockGet).toHaveBeenCalledWith('/groups/group-1/panes');
    expect(result[0].scopeType).toBe('group');
    expect(result[0].scopeId).toBe('group-1');
  });

  it('lists the account panes', async () => {
    mockGet.mockResolvedValue([apiPane]);

    const result = await paneApi.listByAccount();

    expect(mockGet).toHaveBeenCalledWith('/panes');
    expect(result[0].id).toBe('pane-1');
    expect(result[0]).not.toHaveProperty('pinned');
  });

  it('creates a pane with a snake_case body', async () => {
    mockPost.mockResolvedValue(apiPane);

    await paneApi.create({
      scopeType: 'trigger',
      scopeId: 'trig-1',
      name: 'Hourly activity',
      config: { viz: 'bars', dimension: 'hour', range: '24h', interval: '1h' },
    });

    expect(mockPost).toHaveBeenCalledWith('/panes', {
      scope_type: 'trigger',
      scope_id: 'trig-1',
      name: 'Hourly activity',
      config: { viz: 'bars', dimension: 'hour', range: '24h', interval: '1h' },
    });
  });

  it('omits cross and filters from the config when absent', async () => {
    mockPost.mockResolvedValue(apiPane);

    await paneApi.create({
      scopeType: 'trigger',
      scopeId: 'trig-1',
      name: 'x',
      config: { viz: 'bars', dimension: 'hour', range: '24h', interval: '1h' },
    });

    const config = mockPost.mock.calls[0][1].config;
    // `toEqual` ignores undefined properties, so assert the keys explicitly:
    // the API must not receive `cross`/`filters` keys at all.
    expect(Object.keys(config).sort()).toEqual(['dimension', 'interval', 'range', 'viz']);
    expect('cross' in config).toBe(false);
    expect('filters' in config).toBe(false);
  });

  it('omits the range of a pane that follows the page', async () => {
    mockPost.mockResolvedValue({ ...apiPane, config: { ...apiPane.config, range: undefined } });

    const pane = await paneApi.create({
      scopeType: 'trigger',
      scopeId: 'trig-1',
      name: 'x',
      config: { viz: 'bars', dimension: 'hour', interval: '1h' },
    });

    expect('range' in mockPost.mock.calls[0][1].config).toBe(false);
    expect(pane.config.range).toBeUndefined();
  });

  it('includes cross and filters when present', async () => {
    mockPost.mockResolvedValue(apiPane);

    await paneApi.create({
      scopeType: 'group',
      scopeId: 'group-1',
      name: 'x',
      config: {
        viz: 'heatmap',
        dimension: 'hour',
        cross: 'weekday',
        filters: { env: 'prod' },
        range: '7d',
        interval: '1d',
      },
    });

    expect(mockPost.mock.calls[0][1].config).toEqual({
      viz: 'heatmap',
      dimension: 'hour',
      cross: 'weekday',
      filters: { env: 'prod' },
      range: '7d',
      interval: '1d',
    });
  });

  it('updates only the provided fields', async () => {
    mockPatch.mockResolvedValue(apiPane);

    await paneApi.update('pane-1', { width: 'full' });

    expect(mockPatch).toHaveBeenCalledWith('/panes/pane-1', { width: 'full' });
  });

  it('maps the update config to snake_case', async () => {
    mockPatch.mockResolvedValue(apiPane);

    await paneApi.update('pane-1', {
      name: 'Renamed',
      config: { viz: 'donut', dimension: 'weekday', range: '30d', interval: '1d' },
    });

    expect(mockPatch).toHaveBeenCalledWith('/panes/pane-1', {
      name: 'Renamed',
      config: { viz: 'donut', dimension: 'weekday', range: '30d', interval: '1d' },
    });
  });

  it('sends the public flag of an update, false included', async () => {
    mockPatch.mockResolvedValue(apiPane);

    await paneApi.update('pane-1', { public: true });
    await paneApi.update('pane-1', { public: false });

    expect(mockPatch).toHaveBeenNthCalledWith(1, '/panes/pane-1', { public: true });
    expect(mockPatch).toHaveBeenNthCalledWith(2, '/panes/pane-1', { public: false });
  });

  it('treats a pane without the public flag (older API) as private', async () => {
    const { public: _public, ...withoutFlag } = apiPane;
    mockGet.mockResolvedValue([withoutFlag]);

    const [pane] = await paneApi.listByTrigger('trig-1');

    expect(pane.public).toBe(false);
  });

  it('sends the width of an update', async () => {
    mockPatch.mockResolvedValue(apiPane);

    const result = await paneApi.update('pane-1', { width: 'full' });

    expect(mockPatch).toHaveBeenCalledWith('/panes/pane-1', { width: 'full' });
    expect(result.width).toBe('full');
    expect(result.position).toBe(2);
  });

  it('reorders the panes of a trigger or a group in one request', async () => {
    mockPut.mockResolvedValue([apiPane]);

    const result = await paneApi.reorder('trigger', 'trig-1', ['b', 'a']);
    await paneApi.reorder('group', 'group-1', ['c']);

    expect(mockPut).toHaveBeenNthCalledWith(1, '/triggers/trig-1/panes/order', {
      pane_ids: ['b', 'a'],
    });
    expect(mockPut).toHaveBeenNthCalledWith(2, '/groups/group-1/panes/order', { pane_ids: ['c'] });
    expect(result[0].id).toBe('pane-1');
  });

  it('deletes a pane', async () => {
    mockDelete.mockResolvedValue(undefined);

    await paneApi.delete('pane-1');

    expect(mockDelete).toHaveBeenCalledWith('/panes/pane-1');
  });
});

describe('pane measure (BEC-312)', () => {
  it('sends the measure when a pane has one, and leaves it out for a count', async () => {
    mockPost.mockResolvedValue({ ...apiPane, config: { ...apiPane.config, measure: 'sum:cost_usd' } });

    const created = await paneApi.create({
      scopeType: 'trigger',
      scopeId: 'trig-1',
      name: 'Cost',
      config: { viz: 'bars', dimension: 'ticket', interval: '1h', measure: 'sum:cost_usd' },
    });
    expect(mockPost.mock.calls[0][1].config.measure).toBe('sum:cost_usd');
    expect(created.config.measure).toBe('sum:cost_usd');

    await paneApi.create({
      scopeType: 'trigger',
      scopeId: 'trig-1',
      name: 'Count',
      config: { viz: 'bars', dimension: 'ticket', interval: '1h' },
    });
    expect(mockPost.mock.calls[1][1].config).not.toHaveProperty('measure');
  });
});
