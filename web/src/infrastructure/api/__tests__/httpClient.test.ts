import { endSession, markVoluntaryLogout, useAuthStore } from '@/presentation/stores/authStore';
import { getClientId } from '../clientId';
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

  it('retries a stale 401 without a second refresh when the token already changed', async () => {
    let resolveSlow!: (response: Response) => void;
    const slowResponse = new Promise<Response>((resolve) => {
      resolveSlow = resolve;
    });
    const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
      if (isRefresh(url)) return ok({ access_token: 'new-token', expires_in: 900 });
      if (authHeader(init) === 'Bearer new-token') return ok({ ok: true });
      if (String(url).endsWith('/slow')) return slowResponse;
      return unauthorized();
    });
    vi.stubGlobal('fetch', fetchMock);

    const slow = httpClient.get('/slow');
    const fast = httpClient.get('/fast');

    // The fast 401 settles first and rotates the store onto a new token.
    await fast;
    expect(useAuthStore.getState().accessToken).toBe('new-token');

    // The slow 401 lands afterwards carrying the stale token: retry, no rotation.
    resolveSlow(unauthorized());
    await slow;

    expect(refreshCalls(fetchMock)).toHaveLength(1);
  });

  it('dispatches a single auth:logout for concurrent failed refreshes', async () => {
    const fetchMock = vi.fn(async () => unauthorized());
    vi.stubGlobal('fetch', fetchMock);
    const onLogout = vi.fn();
    window.addEventListener('auth:logout', onLogout);

    await Promise.allSettled([
      httpClient.get('/a'),
      httpClient.get('/b'),
      httpClient.get('/c'),
    ]);

    expect(onLogout).toHaveBeenCalledTimes(1);
    expect(useAuthStore.getState().accessToken).toBeNull();
    window.removeEventListener('auth:logout', onLogout);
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

  it('skips refresh and logout on 401 when skipRefresh is true', async () => {
    const fetchMock = vi.fn(async () => ({
      ok: false,
      status: 401,
      json: async () => ({ error: 'invalid_credentials', message: 'invalid current password' }),
      text: async () => JSON.stringify({ error: 'invalid_credentials', message: 'invalid current password' }),
    }) as unknown as Response);
    vi.stubGlobal('fetch', fetchMock);
    const onLogout = vi.fn();
    window.addEventListener('auth:logout', onLogout);

    await expect(
      httpClient.post('/auth/password', { current_password: 'wrong', new_password: 'new-password-123' }, false, true),
    ).rejects.toMatchObject({
      status: 401,
      data: { error: 'invalid_credentials', message: 'invalid current password' },
    });

    expect(refreshCalls(fetchMock)).toHaveLength(0);
    expect(onLogout).not.toHaveBeenCalled();
    expect(useAuthStore.getState().accessToken).toBe('old-token');
    window.removeEventListener('auth:logout', onLogout);
  });
});

describe('HttpClient.getBlob', () => {
  it('sends the bearer token in the header, not the URL, and reads the filename', async () => {
    const blob = new Blob(['a,b']);
    const fetchMock = vi.fn(async () => ({
      ok: true,
      status: 200,
      headers: new Headers({ 'Content-Disposition': 'attachment; filename="t-events.csv"' }),
      blob: async () => blob,
    }));
    vi.stubGlobal('fetch', fetchMock);

    const result = await httpClient.getBlob('/triggers/t1/events/export');

    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).not.toContain('old-token');
    expect(authHeader(init)).toBe('Bearer old-token');
    expect(result).toEqual({ blob, filename: 't-events.csv' });
  });
});

describe('HttpClient voluntary logout', () => {
  it('neither refreshes nor notifies auth:logout on a 401 racing the logout', async () => {
    const fetchMock = vi.fn(async () => unauthorized());
    vi.stubGlobal('fetch', fetchMock);
    const onLogout = vi.fn();
    window.addEventListener('auth:logout', onLogout);

    markVoluntaryLogout();
    await expect(httpClient.get('/triggers')).rejects.toThrow('Session changed');

    expect(refreshCalls(fetchMock)).toHaveLength(0);
    expect(onLogout).not.toHaveBeenCalled();
    window.removeEventListener('auth:logout', onLogout);
  });

  it('a new session alone clears the logout flag: a real expiry notifies', async () => {
    const fetchMock = vi.fn(async () => unauthorized());
    vi.stubGlobal('fetch', fetchMock);
    const onLogout = vi.fn();
    window.addEventListener('auth:logout', onLogout);

    markVoluntaryLogout();
    useAuthStore.getState().startSession('tok-b', 900);
    await expect(httpClient.get('/triggers')).rejects.toThrow('Session expired');

    expect(onLogout).toHaveBeenCalledTimes(1);
    window.removeEventListener('auth:logout', onLogout);
  });

  it('still reports a real expiry once the logout flag is cleared by endSession', async () => {
    const fetchMock = vi.fn(async () => unauthorized());
    vi.stubGlobal('fetch', fetchMock);
    const onLogout = vi.fn();
    window.addEventListener('auth:logout', onLogout);

    markVoluntaryLogout();
    endSession();
    useAuthStore.getState().startSession('tok-b', 900);
    await expect(httpClient.get('/triggers')).rejects.toThrow('Session expired');

    expect(onLogout).toHaveBeenCalledTimes(1);
    window.removeEventListener('auth:logout', onLogout);
  });
});

describe('HttpClient 202 Accepted', () => {
  it('resolves a DELETE answered with 202 and its JSON body', async () => {
    const fetchMock = vi.fn(async () => ok({ success: true, message: 'account deletion accepted' }, 202));
    vi.stubGlobal('fetch', fetchMock);

    const result = await httpClient.delete<{ success: boolean }>('/auth/account', { body: { password: 'my-password-123' } });

    expect(result).toEqual({ success: true, message: 'account deletion accepted' });
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});

describe('HttpClient identity boundary', () => {
  it('a late A refresh failure does not log B out nor notify auth:logout', async () => {
    let resolveRefresh!: (r: Response) => void;
    const fetchMock = vi.fn((url: string) =>
      isRefresh(url)
        ? new Promise<Response>((r) => (resolveRefresh = r))
        : Promise.resolve(unauthorized()),
    );
    vi.stubGlobal('fetch', fetchMock);
    const onLogout = vi.fn();
    window.addEventListener('auth:logout', onLogout);

    const pending = httpClient.get('/triggers').catch((e: Error) => e);
    await vi.waitFor(() => expect(refreshCalls(fetchMock)).toHaveLength(1));

    endSession();
    useAuthStore.getState().startSession('tok-b', 900);
    resolveRefresh(unauthorized());

    expect(((await pending) as Error).message).toBe('Session changed');
    expect(onLogout).not.toHaveBeenCalled();
    expect(useAuthStore.getState().accessToken).toBe('tok-b');
    window.removeEventListener('auth:logout', onLogout);
  });

  it('does not hand a response from the previous identity to the caller', async () => {
    let resolveSlow!: (r: Response) => void;
    vi.stubGlobal(
      'fetch',
      vi.fn(() => new Promise<Response>((r) => (resolveSlow = r))),
    );

    const pending = httpClient.get('/triggers').catch((e: Error) => e);
    endSession();
    useAuthStore.getState().startSession('tok-b', 900);
    resolveSlow(ok({ secret: 'of-a' }));

    expect(((await pending) as Error).message).toBe('Session changed');
  });
});

describe('HttpClient tab identity', () => {
  it('sends the tab client id on authenticated requests only', async () => {
    const fetchMock = vi.fn(async () => ok({}));
    vi.stubGlobal('fetch', fetchMock);

    await httpClient.post('/triggers/t1/events', {});
    await httpClient.post('/auth/login', {}, true);

    const headersOf = (i: number) =>
      (fetchMock.mock.calls[i] as unknown as [string, RequestInit])[1].headers as Record<string, string>;
    expect(headersOf(0)['X-Ostrakon-Client-Id']).toBe(getClientId());
    expect(headersOf(1)['X-Ostrakon-Client-Id']).toBeUndefined();
  });
});

describe('HttpClient signed-out stragglers', () => {
  it('queries firing after a voluntary logout neither refresh nor notify', async () => {
    const fetchMock = vi.fn(async () => unauthorized());
    vi.stubGlobal('fetch', fetchMock);
    const onLogout = vi.fn();
    window.addEventListener('auth:logout', onLogout);

    markVoluntaryLogout();
    endSession();
    const results = await Promise.allSettled([
      httpClient.get('/tenants'),
      httpClient.get('/groups?owner=all'),
      httpClient.get('/triggers?owner=all'),
    ]);

    expect(results.every((r) => r.status === 'rejected')).toBe(true);
    expect(refreshCalls(fetchMock)).toHaveLength(0);
    expect(onLogout).not.toHaveBeenCalled();
    window.removeEventListener('auth:logout', onLogout);
  });

  it('still refreshes and notifies when a session (account) exists without a token', async () => {
    const fetchMock = vi.fn(async (url: unknown) => (isRefresh(url) ? ({ ok: false, status: 400 } as Response) : unauthorized()));
    vi.stubGlobal('fetch', fetchMock);
    const onLogout = vi.fn();
    window.addEventListener('auth:logout', onLogout);

    useAuthStore.setState({
      accessToken: null,
      tokenExpiry: null,
      account: { id: 'a1' } as never,
    });
    await expect(httpClient.get('/tenants')).rejects.toThrow('Session expired');

    expect(refreshCalls(fetchMock)).toHaveLength(1);
    expect(onLogout).toHaveBeenCalledTimes(1);
    window.removeEventListener('auth:logout', onLogout);
  });
});
