import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import { Account } from '@/domain/entities/Account';
import { authRepository } from '@/infrastructure/repositories';
import { markDevicePending } from '@/shared/utils/devicePending';
import { queryClient } from '../../providers/queryClient';
import { useAuthStore, endSession, isVoluntaryLogout } from '../../stores/authStore';
import { useLogin, useRegister, useChangePassword, useMe, useAuthListener } from '../useAuth';

// Mock react-router-dom
const mockNavigate = vi.fn();
const routerState = vi.hoisted(() => ({ pathname: '/', search: '' }));
vi.mock('react-router-dom', () => ({
  useNavigate: () => mockNavigate,
  useLocation: () => ({ pathname: routerState.pathname }),
  useSearchParams: () => [new URLSearchParams(routerState.search)],
}));

beforeEach(() => {
  routerState.pathname = '/';
  routerState.search = '';
});

vi.mock('sonner', () => ({
  toast: { error: vi.fn() },
}));

vi.mock('@/infrastructure/repositories', () => ({
  authRepository: {
    login: vi.fn(),
    register: vi.fn(),
    logout: vi.fn(),
    changePassword: vi.fn(),
    getMe: vi.fn(),
    deleteAccount: vi.fn(),
    updateDisplayName: vi.fn(),
  },
  triggerRepository: {},
  eventRepository: {},
  apiKeyRepository: {},
  publicTriggerRepository: {},
}));

const createWrapper = () => {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
};

const mockAccount: Account = {
  id: 'user-1',
  plan: 'free',
  limits: { maxTriggers: 5, rpm: 10, retention: '30d', isUnlimited: false },
  createdAt: '2024-01-01',
};

describe('useLogin', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    routerState.pathname = '/';
    routerState.search = '';
    useAuthStore.setState({
      accessToken: null,
      tokenExpiry: null,
      account: null,
      _hasHydrated: false,
    });
  });

  it('sets tokens and navigates on successful login', async () => {
    vi.mocked(authRepository.login).mockResolvedValue({
      accessToken: 'access-123',
      refreshToken: 'refresh-123',
      expiresIn: 900,
    });
    vi.mocked(authRepository.getMe).mockResolvedValue(mockAccount);

    const { result } = renderHook(() => useLogin(), {
      wrapper: createWrapper(),
    });

    result.current.mutate({ identifier: 'alice', password: 'test-password' });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(useAuthStore.getState().accessToken).toBe('access-123');
    expect(useAuthStore.getState().tokenExpiry).not.toBeNull();
    expect(mockNavigate).toHaveBeenCalledWith('/dashboard');
  });

  it('after login, resumes the device page when a CLI login code is waiting', async () => {
    markDevicePending();
    routerState.search = `?redirect=${encodeURIComponent('/invitations/tok')}`;
    vi.mocked(authRepository.login).mockResolvedValue({
      accessToken: 'access-123',
      refreshToken: 'refresh-123',
      expiresIn: 900,
    });
    vi.mocked(authRepository.getMe).mockResolvedValue(mockAccount);

    const { result } = renderHook(() => useLogin(), { wrapper: createWrapper() });
    result.current.mutate({ identifier: 'alice', password: 'pw' });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(mockNavigate).toHaveBeenCalledWith('/device');
    sessionStorage.clear();
  });

  it.each([
    ['an invitation page', '/invitations/tok', '/invitations/tok'],
    ['an external url', 'https://evil.example', '/dashboard'],
    ['another internal page', '/settings', '/dashboard'],
    ['an encoded slash', '/invitations%2Ftok', '/dashboard'],
  ])('after login, redirect to %s goes to %s', async (_name, redirect, expected) => {
    routerState.search = `?redirect=${encodeURIComponent(redirect)}`;
    vi.mocked(authRepository.login).mockResolvedValue({
      accessToken: 'access-123',
      refreshToken: 'refresh-123',
      expiresIn: 900,
    });
    vi.mocked(authRepository.getMe).mockResolvedValue(mockAccount);

    const { result } = renderHook(() => useLogin(), { wrapper: createWrapper() });
    result.current.mutate({ identifier: 'alice', password: 'test-password' });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(mockNavigate).toHaveBeenCalledWith(expected);
  });

  it('does not set tokens on failed login', async () => {
    vi.mocked(authRepository.login).mockResolvedValue({
      accessToken: '',
      refreshToken: '',
      expiresIn: 0,
    });

    const { result } = renderHook(() => useLogin(), {
      wrapper: createWrapper(),
    });

    result.current.mutate({ identifier: 'alice', password: 'bad-password' });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(useAuthStore.getState().accessToken).toBeNull();
    expect(mockNavigate).not.toHaveBeenCalled();
  });
});

describe('useRegister', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    routerState.pathname = '/';
    routerState.search = '';
    useAuthStore.setState({
      accessToken: null,
      tokenExpiry: null,
      account: null,
      _hasHydrated: false,
    });
  });

  it('registers, starts session, and navigates on success', async () => {
    vi.mocked(authRepository.register).mockResolvedValue({
      accountId: 'user-1',
      username: 'alice',
      email: 'alice@example.com',
      accessToken: 'access-123',
      refreshToken: 'refresh-123',
      expiresIn: 900,
    });
    vi.mocked(authRepository.getMe).mockResolvedValue(mockAccount);

    const { result } = renderHook(() => useRegister(), {
      wrapper: createWrapper(),
    });

    result.current.mutate({
      username: 'alice',
      email: 'alice@example.com',
      password: 'correct-horse-battery',
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(authRepository.register).toHaveBeenCalledWith(
      'alice',
      'alice@example.com',
      'correct-horse-battery',
    );
    expect(useAuthStore.getState().accessToken).toBe('access-123');
    expect(mockNavigate).toHaveBeenCalledWith('/dashboard');
  });
});

describe('useChangePassword', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('calls changePassword and returns success', async () => {
    vi.mocked(authRepository.changePassword).mockResolvedValue({ status: 'ok' });

    const { result } = renderHook(() => useChangePassword(), {
      wrapper: createWrapper(),
    });

    result.current.mutate({
      currentPassword: 'old-password-123',
      newPassword: 'new-password-456',
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data).toEqual({ success: true });
    expect(authRepository.changePassword).toHaveBeenCalledWith(
      'old-password-123',
      'new-password-456',
    );
    // Sessions are revoked server-side: in-flight 401s must not report an expiry.
    expect(isVoluntaryLogout()).toBe(true);
    endSession();
  });

  it('does not flag a logout when the change fails', async () => {
    vi.mocked(authRepository.changePassword).mockRejectedValue(
      Object.assign(new Error('bad'), { status: 403, data: { error: 'invalid_credentials' } }),
    );

    const { result } = renderHook(() => useChangePassword(), {
      wrapper: createWrapper(),
    });

    result.current.mutate({ currentPassword: 'wrong', newPassword: 'new-password-456' });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data).toMatchObject({ success: false });
    expect(isVoluntaryLogout()).toBe(false);
  });
});

describe('useMe', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useAuthStore.setState({
      accessToken: null,
      tokenExpiry: null,
      account: null,
      _hasHydrated: false,
    });
  });

  it('fetches current user and sets account in store', async () => {
    vi.mocked(authRepository.getMe).mockResolvedValue(mockAccount);

    const { result } = renderHook(() => useMe(), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data).toEqual(mockAccount);
    expect(useAuthStore.getState().account).toEqual(mockAccount);
  });

  it('handles error when not authenticated', async () => {
    vi.mocked(authRepository.getMe).mockRejectedValue(new Error('Unauthorized'));

    const { result } = renderHook(() => useMe(), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(useAuthStore.getState().account).toBeNull();
  });
});

describe('identity boundary', () => {
  // The app-wide singleton, as QueryProvider provides it.
  const appWrapper = ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  const accountA: Account = { ...mockAccount, id: 'user-a' };
  const accountB: Account = { ...mockAccount, id: 'user-b' };

  beforeEach(() => {
    vi.clearAllMocks();
    queryClient.clear();
    useAuthStore.setState({ accessToken: null, tokenExpiry: null, account: null });
  });

  it('useMe returns B, never A, after A logs out and B logs in without a reload', async () => {
    useAuthStore.getState().startSession('tok-a', 900);
    vi.mocked(authRepository.getMe).mockResolvedValue(accountA);
    const first = renderHook(() => useMe(), { wrapper: appWrapper });
    await waitFor(() => expect(first.result.current.data).toEqual(accountA));
    first.unmount();

    endSession();
    useAuthStore.getState().startSession('tok-b', 900);
    let resolveB!: (a: Account) => void;
    vi.mocked(authRepository.getMe).mockReturnValue(new Promise((r) => (resolveB = r)));

    const second = renderHook(() => useMe(), { wrapper: appWrapper });
    // Slow network: nothing of A may show up while B's profile is loading.
    expect(second.result.current.data).toBeUndefined();
    expect(useAuthStore.getState().account).toBeNull();

    resolveB(accountB);
    await waitFor(() => expect(second.result.current.data).toEqual(accountB));
    expect(useAuthStore.getState().account).toEqual(accountB);
  });

  it('a late profile response of A neither writes B account nor B cache', async () => {
    useAuthStore.getState().startSession('tok-a', 900);
    let resolveA!: (a: Account) => void;
    vi.mocked(authRepository.getMe).mockReturnValueOnce(new Promise((r) => (resolveA = r)));
    const first = renderHook(() => useMe(), { wrapper: appWrapper });

    endSession();
    useAuthStore.getState().startSession('tok-b', 900);
    useAuthStore.getState().setAccount(accountB);
    queryClient.setQueryData(['me'], accountB);

    resolveA(accountA);
    await new Promise((r) => setTimeout(r, 0));

    expect(useAuthStore.getState().account).toEqual(accountB);
    expect(queryClient.getQueryData(['me'])).toEqual(accountB);
    first.unmount();
  });

  it('a late getMe in the login flow does not write the account after a logout', async () => {
    vi.mocked(authRepository.login).mockResolvedValue({
      accessToken: 'tok-a',
      refreshToken: 'r',
      expiresIn: 900,
    });
    let resolveMe!: (a: Account) => void;
    vi.mocked(authRepository.getMe).mockReturnValue(new Promise((r) => (resolveMe = r)));
    const { result } = renderHook(() => useLogin(), { wrapper: appWrapper });

    result.current.mutate({ identifier: 'alice', password: 'secret' });
    await waitFor(() => expect(useAuthStore.getState().accessToken).toBe('tok-a'));
    endSession();
    resolveMe(accountA);
    await waitFor(() => expect(result.current.isSuccess).toBe(true));

    expect(useAuthStore.getState().account).toBeNull();
  });

  it('auth:logout (401) applies the same policy as logout: store and cache purged', () => {
    useAuthStore.getState().startSession('tok-a', 900);
    queryClient.setQueryData(['me'], accountA);
    renderHook(() => useAuthListener(), { wrapper: appWrapper });

    window.dispatchEvent(new CustomEvent('auth:logout'));

    expect(useAuthStore.getState().accessToken).toBeNull();
    expect(queryClient.getQueryData(['me'])).toBeUndefined();
    expect(mockNavigate).toHaveBeenCalledWith('/auth/login');
  });

  it('auth:logout on an invitation page comes back to it after logging in again', () => {
    routerState.pathname = '/invitations/tok';
    renderHook(() => useAuthListener(), { wrapper: appWrapper });

    window.dispatchEvent(new CustomEvent('auth:logout'));

    expect(mockNavigate).toHaveBeenCalledWith('/auth/login?redirect=%2Finvitations%2Ftok');
  });

  it('auth:logout elsewhere does not carry the page into the login url', () => {
    routerState.pathname = '/settings';
    renderHook(() => useAuthListener(), { wrapper: appWrapper });

    window.dispatchEvent(new CustomEvent('auth:logout'));

    expect(mockNavigate).toHaveBeenCalledWith('/auth/login');
  });
});
