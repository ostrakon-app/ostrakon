import { httpClient } from '../httpClient';
import { systemApi } from '../systemApi';

vi.mock('../httpClient', () => ({
  httpClient: { get: vi.fn() },
}));

describe('systemApi', () => {
  beforeEach(() => vi.clearAllMocks());

  it('fetches /system/info and maps snake_case fields', async () => {
    vi.mocked(httpClient.get).mockResolvedValue({
      version: 'v0.6.1',
      commit: 'abcdef1234567890',
      build_date: '2026-11-18T10:00:00Z',
      environment: 'prod',
      migration: { applied: 12, expected: 13, dirty: true },
      timescaledb_version: '2.24.0',
    });

    const info = await systemApi.info();

    expect(httpClient.get).toHaveBeenCalledWith('/system/info');
    expect(info).toEqual({
      version: 'v0.6.1',
      commit: 'abcdef1234567890',
      buildDate: '2026-11-18T10:00:00Z',
      environment: 'prod',
      migration: { applied: 12, expected: 13, dirty: true },
      timescaledbVersion: '2.24.0',
    });
  });
});
