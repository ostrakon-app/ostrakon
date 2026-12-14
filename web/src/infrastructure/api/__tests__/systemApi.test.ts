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
      edition: 'community',
      plans_enabled: false,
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
      edition: 'community',
      plansEnabled: false,
      migration: { applied: 12, expected: 13, dirty: true },
      timescaledbVersion: '2.24.0',
    });
  });

  it('reads an API older than the editions as a SaaS one, which always had plans', async () => {
    vi.mocked(httpClient.get).mockResolvedValue({
      version: 'v0.5.0',
      commit: 'abcdef1234567890',
      build_date: '2026-11-18T10:00:00Z',
      environment: 'prod',
      migration: { applied: 12, expected: 12, dirty: false },
      timescaledb_version: '2.24.0',
    });

    const info = await systemApi.info();

    expect(info.edition).toBe('saas');
    expect(info.plansEnabled).toBe(true);
  });

  it('maps the reduced payload of a non-admin without admin-only fields', async () => {
    vi.mocked(httpClient.get).mockResolvedValue({ version: 'v0.6.1', edition: 'community', plans_enabled: false });

    const info = await systemApi.info();

    expect(info).toEqual({
      version: 'v0.6.1',
      commit: undefined,
      buildDate: undefined,
      environment: undefined,
      edition: 'community',
      plansEnabled: false,
      migration: undefined,
      timescaledbVersion: undefined,
    });
  });
});
