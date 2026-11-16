import { useAuthStore } from '@/presentation/stores/authStore';
import { httpClient } from '../httpClient';

function ok(body: unknown, status = 200): Response {
  return {
    ok: true,
    status,
    json: async () => body,
    text: async () => JSON.stringify(body),
  } as unknown as Response;
}

function unauthorized(): Response {
  return {
    ok: false,
    status: 401,
    json: async () => ({}),
    text: async () => '',
  } as unknown as Response;
}

function isRefresh(url: unknown): boolean {
  return String(url).endsWith('/auth/refresh');
}

function authHeader(init?: RequestInit): string | undefined {
  return (init?.headers as Record<string, string> | undefined)?.Authorization;
}

const refreshCalls = (fetchMock: ReturnType<typeof vi.fn>) =>
  fetchMock.mock.calls.filter(([url]) => isRefresh(url));

beforeEach(() => {
  localStorage.clear();
  useAuthStore.setState({
    accessToken: 'old-token',
    tokenExpiry: Date.now() + 900_000,
    account: null,
    _hasHydrated: true,
    isRefreshing: false,
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('HttpClient 401 handling', () => {
  it('refreshes once and replays the request when the refresh succeeds', async () => {
    const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
      if (isRefresh(url)) return ok({ access_token: 'new-token', expires_in: 900 });
      if (authHeader(init) === 'Bearer new-token') return ok({ id: 'trigger-1' });
      return unauthorized();
    });
    vi.stubGlobal('fetch', fetchMock);

    const result = await httpClient.get<{ id: string }>('/triggers');

    expect(result).toEqual({ id: 'trigger-1' });
    expect(refreshCalls(fetchMock)).toHaveLength(1);
    expect(useAuthStore.getState().accessToken).toBe('new-token');
  });

  it('coalesces concurrent 401s into a single refresh request', async () => {
    const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
      if (isRefresh(url)) return ok({ access_token: 'new-token', expires_in: 900 });
      if (authHeader(init) === 'Bearer new-token') return ok({ ok: true });
      return unauthorized();
    });
    vi.stubGlobal('fetch', fetchMock);

    await Promise.all([httpClient.get('/a'), httpClient.get('/b')]);

    expect(refreshCalls(fetchMock)).toHaveLength(1);
    expect(useAuthStore.getState().accessToken).toBe('new-token');
  });

  it('shares the in-flight refresh between the store and the interceptor', async () => {
    const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
      if (isRefresh(url)) return ok({ access_token: 'new-token', expires_in: 900 });
      if (authHeader(init) === 'Bearer new-token') return ok({ ok: true });
      return unauthorized();
    });
    vi.stubGlobal('fetch', fetchMock);

    await Promise.all([
      useAuthStore.getState().attemptRefresh(),
      httpClient.get('/a'),
      httpClient.get('/b'),
    ]);

    expect(refreshCalls(fetchMock)).toHaveLength(1);
  });

  it('rejects pending requests and logs out when the refresh fails', async () => {
    const fetchMock = vi.fn(async (url: string) => {
      if (isRefresh(url)) return unauthorized();
      return unauthorized();
    });
    vi.stubGlobal('fetch', fetchMock);
    const onLogout = vi.fn();
    window.addEventListener('auth:logout', onLogout);

    await expect(httpClient.get('/triggers')).rejects.toThrow('Session expired');

    expect(onLogout).toHaveBeenCalledTimes(1);
    expect(useAuthStore.getState().accessToken).toBeNull();
    window.removeEventListener('auth:logout', onLogout);
  });
});
