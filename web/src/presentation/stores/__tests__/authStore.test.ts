import { queryClient } from '../../providers/queryClient';
import { REFRESH_TIMEOUT_MS, endSession, useAuthStore } from '../authStore';

beforeEach(() => {
  useAuthStore.setState({
    accessToken: null,
    tokenExpiry: null,
    account: null,
    _hasHydrated: false,
    isRefreshing: false,
  });
  localStorage.clear();
});

describe('useAuthStore', () => {
  describe('setTokens', () => {
    it('stores access token and computes expiry', () => {
      const now = Date.now();
      vi.useFakeTimers({ now });

      useAuthStore.getState().setTokens('access-123', 900);
      const state = useAuthStore.getState();

      expect(state.accessToken).toBe('access-123');
      expect(state.tokenExpiry).toBe(now + 900_000);
      expect(state.isRefreshing).toBe(false);

      vi.useRealTimers();
    });

    it('clears isRefreshing flag', () => {
      useAuthStore.setState({ isRefreshing: true });
      useAuthStore.getState().setTokens('access-123', 900);
      expect(useAuthStore.getState().isRefreshing).toBe(false);
    });
  });

  describe('logout', () => {
    it('clears all auth state', () => {
      useAuthStore.getState().setTokens('a', 900);
      useAuthStore.getState().logout();
      const state = useAuthStore.getState();

      expect(state.accessToken).toBeNull();
      expect(state.tokenExpiry).toBeNull();
      expect(state.account).toBeNull();
      expect(state.isRefreshing).toBe(false);
    });
  });

  describe('isTokenExpired', () => {
    it('returns true when no expiry set', () => {
      expect(useAuthStore.getState().isTokenExpired()).toBe(true);
    });

    it('returns false when token is fresh', () => {
      const now = Date.now();
      vi.useFakeTimers({ now });

      useAuthStore.getState().setTokens('a', 900);
      expect(useAuthStore.getState().isTokenExpired()).toBe(false);

      vi.useRealTimers();
    });

    it('returns true when less than 1 minute remaining', () => {
      const now = Date.now();
      vi.useFakeTimers({ now });

      useAuthStore.getState().setTokens('a', 30); // 30 seconds
      expect(useAuthStore.getState().isTokenExpired()).toBe(true);

      vi.useRealTimers();
    });

    it('returns true when token has expired', () => {
      const now = Date.now();
      vi.useFakeTimers({ now });

      useAuthStore.getState().setTokens('a', 900);

      vi.advanceTimersByTime(901_000);
      expect(useAuthStore.getState().isTokenExpired()).toBe(true);

      vi.useRealTimers();
    });
  });

  describe('isTokenExpired', () => {
    it('returns true when token expiry is in the past', () => {
      useAuthStore.setState({ tokenExpiry: Date.now() - 1000 });
      expect(useAuthStore.getState().isTokenExpired()).toBe(true);
    });

    it('returns false when token expiry is in the future', () => {
      useAuthStore.setState({ tokenExpiry: Date.now() + 600_000 });
      expect(useAuthStore.getState().isTokenExpired()).toBe(false);
    });
  });

  describe('setAccount', () => {
    it('stores account data', () => {
      const account = { id: 'acc-1', email: 'test@test.com', username: 'test' } as never;
      useAuthStore.getState().setAccount(account);
      expect(useAuthStore.getState().account).toEqual(account);
    });
  });

  describe('attemptRefresh', () => {
    afterEach(() => {
      vi.unstubAllGlobals();
      vi.useRealTimers();
    });

    it('coalesces concurrent attempts into a single request', async () => {
      const fetchMock = vi.fn().mockResolvedValue({
        ok: true,
        json: async () => ({ access_token: 'fresh', expires_in: 900 }),
      });
      vi.stubGlobal('fetch', fetchMock);

      const [first, second] = await Promise.all([
        useAuthStore.getState().attemptRefresh(),
        useAuthStore.getState().attemptRefresh(),
      ]);

      expect(fetchMock).toHaveBeenCalledTimes(1);
      expect(first).toBe(true);
      expect(second).toBe(true);
      expect(useAuthStore.getState().accessToken).toBe('fresh');
    });

    it('notifies SSE listeners once the refresh succeeds', async () => {
      const fetchMock = vi.fn().mockResolvedValue({
        ok: true,
        json: async () => ({ access_token: 'fresh', expires_in: 900 }),
      });
      vi.stubGlobal('fetch', fetchMock);
      const onTokenRefreshed = vi.fn();
      window.addEventListener('auth:token-refreshed', onTokenRefreshed);

      await useAuthStore.getState().attemptRefresh();

      expect(onTokenRefreshed).toHaveBeenCalledTimes(1);
      window.removeEventListener('auth:token-refreshed', onTokenRefreshed);
    });

    it('aborts and logs out when the refresh request times out', async () => {
      useAuthStore.getState().setTokens('old-token', 900);

      vi.useFakeTimers();
      const fetchMock = vi.fn(
        (_url: string, init?: RequestInit) =>
          new Promise<Response>((_resolve, reject) => {
            init?.signal?.addEventListener('abort', () => {
              reject(new DOMException('The operation was aborted.', 'AbortError'));
            });
          }),
      );
      vi.stubGlobal('fetch', fetchMock);

      const pending = useAuthStore.getState().attemptRefresh();
      expect(useAuthStore.getState().isRefreshing).toBe(true);

      await vi.advanceTimersByTimeAsync(REFRESH_TIMEOUT_MS);
      const refreshed = await pending;

      expect(refreshed).toBe(false);
      expect(useAuthStore.getState().accessToken).toBeNull();
      expect(useAuthStore.getState().isRefreshing).toBe(false);
    });
  });
});

describe('session boundary', () => {
  const refreshOk = (token: string) => ({
    ok: true,
    json: async () => ({ access_token: token, expires_in: 900 }),
  });

  // A fetch the test resolves by hand, to model a slow network.
  const deferredFetch = () => {
    let resolve!: (r: unknown) => void;
    const fetchMock = vi.fn(() => new Promise((r) => (resolve = r)));
    vi.stubGlobal('fetch', fetchMock);
    return { fetchMock, resolve: (r: unknown) => resolve(r) };
  };

  beforeEach(() => {
    queryClient.clear();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('endSession drops auth state and every cached query', () => {
    useAuthStore.getState().startSession('a', 900);
    useAuthStore.getState().setAccount({ id: 'acc-a' } as never);
    queryClient.setQueryData(['me'], { id: 'acc-a' });
    queryClient.setQueryData(['triggers', 'list'], [1]);

    endSession();

    expect(useAuthStore.getState().accessToken).toBeNull();
    expect(useAuthStore.getState().account).toBeNull();
    expect(queryClient.getQueryData(['me'])).toBeUndefined();
    expect(queryClient.getQueryData(['triggers', 'list'])).toBeUndefined();
  });

  it('endSession resets the workspace selection but keeps device preferences', async () => {
    const { useWorkspaceStore } = await import('../workspaceStore');
    const { useThemeStore } = await import('../themeStore');
    useWorkspaceStore.getState().setActiveWorkspace('org-of-a');
    const themeBefore = useThemeStore.getState();

    endSession();

    expect(useWorkspaceStore.getState().activeWorkspaceId).not.toBe('org-of-a');
    expect(useWorkspaceStore.getState().chosen).toBe(false);
    expect(useThemeStore.getState()).toBe(themeBefore);
  });

  it('startSession purges the previous identity cache', () => {
    queryClient.setQueryData(['me'], { id: 'acc-a' });

    useAuthStore.getState().startSession('b', 900);

    expect(queryClient.getQueryData(['me'])).toBeUndefined();
    expect(useAuthStore.getState().accessToken).toBe('b');
  });

  it('a late refresh success after logout does not resurrect a token', async () => {
    useAuthStore.getState().startSession('a', 900);
    const { resolve } = deferredFetch();
    const pending = useAuthStore.getState().attemptRefresh();

    endSession();
    resolve(refreshOk('late-a'));

    expect(await pending).toBe(false);
    expect(useAuthStore.getState().accessToken).toBeNull();
    expect(useAuthStore.getState().tokenExpiry).toBeNull();
  });

  it('a late refresh success of A does not overwrite the credentials of B', async () => {
    useAuthStore.getState().startSession('a', 900);
    const { resolve } = deferredFetch();
    const pending = useAuthStore.getState().attemptRefresh();

    endSession();
    useAuthStore.getState().startSession('b', 900);
    resolve(refreshOk('late-a'));
    await pending;

    expect(useAuthStore.getState().accessToken).toBe('b');
  });

  it('a late refresh failure of A does not log B out', async () => {
    useAuthStore.getState().startSession('a', 900);
    const { resolve } = deferredFetch();
    const pending = useAuthStore.getState().attemptRefresh();

    endSession();
    useAuthStore.getState().startSession('b', 900);
    queryClient.setQueryData(['me'], { id: 'acc-b' });
    resolve({ ok: false });

    expect(await pending).toBe(false);
    expect(useAuthStore.getState().accessToken).toBe('b');
    expect(queryClient.getQueryData(['me'])).toEqual({ id: 'acc-b' });
  });

  it('B does not coalesce onto the in-flight refresh of A', async () => {
    useAuthStore.getState().startSession('a', 900);
    const first = deferredFetch();
    const pendingA = useAuthStore.getState().attemptRefresh();

    endSession();
    useAuthStore.getState().startSession('b', 900);
    const fetchB = vi.fn().mockResolvedValue(refreshOk('fresh-b'));
    vi.stubGlobal('fetch', fetchB);
    const pendingB = useAuthStore.getState().attemptRefresh();

    expect(fetchB).toHaveBeenCalledTimes(1);
    expect(await pendingB).toBe(true);
    first.resolve(refreshOk('late-a'));
    await pendingA;
    expect(useAuthStore.getState().accessToken).toBe('fresh-b');
  });

  it('the finally of a stale attempt keeps the newer attempt coalesced', async () => {
    useAuthStore.getState().startSession('a', 900);
    const first = deferredFetch();
    const pendingA = useAuthStore.getState().attemptRefresh();

    endSession();
    useAuthStore.getState().startSession('b', 900);
    const second = deferredFetch();
    const pendingB1 = useAuthStore.getState().attemptRefresh();

    first.resolve(refreshOk('late-a'));
    await pendingA;
    // A's finally ran: a third caller must still join B's attempt.
    const pendingB2 = useAuthStore.getState().attemptRefresh();
    expect(second.fetchMock).toHaveBeenCalledTimes(1);

    second.resolve(refreshOk('fresh-b'));
    expect(await Promise.all([pendingB1, pendingB2])).toEqual([true, true]);
  });

  it('a failed refresh ends the session like a logout (cache purged)', async () => {
    useAuthStore.getState().startSession('a', 900);
    queryClient.setQueryData(['me'], { id: 'acc-a' });
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false }));

    expect(await useAuthStore.getState().attemptRefresh()).toBe(false);

    expect(useAuthStore.getState().accessToken).toBeNull();
    expect(queryClient.getQueryData(['me'])).toBeUndefined();
  });
});
