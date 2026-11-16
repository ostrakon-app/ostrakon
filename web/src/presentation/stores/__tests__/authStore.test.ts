import { REFRESH_TIMEOUT_MS, useAuthStore } from '../authStore';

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
