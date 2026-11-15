import { act, renderHook } from '@testing-library/react';
import { useAuthStore } from '../../stores/authStore';
import { useIsAuthenticated } from '../useIsAuthenticated';

describe('useIsAuthenticated', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    useAuthStore.setState({
      accessToken: null,
      tokenExpiry: null,
      account: null,
      _hasHydrated: false,
      isRefreshing: false,
    });
  });

  afterEach(() => {
    vi.clearAllTimers();
    vi.useRealTimers();
  });

  it('returns false without a token', () => {
    const { result } = renderHook(() => useIsAuthenticated());

    expect(result.current).toBe(false);
  });

  it('returns true while the token is valid', () => {
    useAuthStore.setState({
      accessToken: 'access-123',
      tokenExpiry: Date.now() + 60_000,
    });

    const { result } = renderHook(() => useIsAuthenticated());

    expect(result.current).toBe(true);
  });

  it('returns false when the token is already expired', () => {
    useAuthStore.setState({
      accessToken: 'access-123',
      tokenExpiry: Date.now() - 1,
    });

    const { result } = renderHook(() => useIsAuthenticated());

    expect(result.current).toBe(false);
  });

  it('flips to false at expiry without user action', () => {
    useAuthStore.setState({
      accessToken: 'access-123',
      tokenExpiry: Date.now() + 5_000,
    });

    const { result } = renderHook(() => useIsAuthenticated());
    expect(result.current).toBe(true);

    act(() => {
      vi.advanceTimersByTime(5_000);
    });

    expect(result.current).toBe(false);
  });

  it('stays true when the token is refreshed before expiry', () => {
    useAuthStore.setState({
      accessToken: 'access-123',
      tokenExpiry: Date.now() + 5_000,
    });

    const { result } = renderHook(() => useIsAuthenticated());

    act(() => {
      vi.advanceTimersByTime(3_000);
      useAuthStore.getState().setTokens('access-456', 900);
    });

    act(() => {
      vi.advanceTimersByTime(5_000);
    });

    expect(result.current).toBe(true);
  });
});
