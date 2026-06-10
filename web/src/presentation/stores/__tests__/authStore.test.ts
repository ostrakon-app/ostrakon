import { useAuthStore } from '../authStore';

beforeEach(() => {
  useAuthStore.setState({
    accessToken: null,
    tokenExpiry: null,
    account: null,
    isAuthenticated: false,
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
      expect(state.isAuthenticated).toBe(true);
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
      expect(state.isAuthenticated).toBe(false);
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

  describe('hydrate', () => {
    it('sets authenticated when token present and not expired', () => {
      const now = Date.now();
      vi.useFakeTimers({ now });

      useAuthStore.setState({
        accessToken: 'valid',
        tokenExpiry: now + 600_000,
        isAuthenticated: false,
      });

      useAuthStore.getState().hydrate();
      expect(useAuthStore.getState().isAuthenticated).toBe(true);

      vi.useRealTimers();
    });

    it('sets unauthenticated when token expired', () => {
      useAuthStore.setState({
        accessToken: 'expired',
        tokenExpiry: Date.now() - 1000,
        isAuthenticated: true,
      });

      useAuthStore.getState().hydrate();
      expect(useAuthStore.getState().isAuthenticated).toBe(false);
    });

    it('sets unauthenticated when no token', () => {
      useAuthStore.setState({ accessToken: null, tokenExpiry: null });
      useAuthStore.getState().hydrate();
      expect(useAuthStore.getState().isAuthenticated).toBe(false);
    });
  });

  describe('setAccount', () => {
    it('stores account data', () => {
      const account = { id: 'acc-1', email: 'test@test.com', username: 'test' } as never;
      useAuthStore.getState().setAccount(account);
      expect(useAuthStore.getState().account).toEqual(account);
    });
  });
});
