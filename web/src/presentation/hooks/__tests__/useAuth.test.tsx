import { renderHook, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import React from 'react';
import { useLogin, useRegister, useRotateOsp, useMe } from '../useAuth';
import { authRepository } from '@/infrastructure/repositories';
import { useAuthStore } from '../../stores/authStore';
import { Account } from '@/domain/entities/Account';

// Mock react-router-dom
const mockNavigate = vi.fn();
vi.mock('react-router-dom', () => ({
  useNavigate: () => mockNavigate,
}));

vi.mock('sonner', () => ({
  toast: { error: vi.fn() },
}));

vi.mock('@/infrastructure/repositories', () => ({
  authRepository: {
    login: vi.fn(),
    register: vi.fn(),
    logout: vi.fn(),
    refresh: vi.fn(),
    rotate: vi.fn(),
    getMe: vi.fn(),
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
    useAuthStore.setState({
      accessToken: null,
      tokenExpiry: null,
      account: null,
      isAuthenticated: false,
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

    result.current.mutate('test-osp');

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(useAuthStore.getState().accessToken).toBe('access-123');
    expect(useAuthStore.getState().isAuthenticated).toBe(true);
    expect(mockNavigate).toHaveBeenCalledWith('/dashboard');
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

    result.current.mutate('bad-osp');

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(useAuthStore.getState().isAuthenticated).toBe(false);
    expect(mockNavigate).not.toHaveBeenCalled();
  });
});

describe('useRegister', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('calls register use case', async () => {
    vi.mocked(authRepository.register).mockResolvedValue({
      accountId: 'user-1',
      osp: 'generated-osp',
    });

    const { result } = renderHook(() => useRegister(), {
      wrapper: createWrapper(),
    });

    result.current.mutate();

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(authRepository.register).toHaveBeenCalled();
  });
});

describe('useRotateOsp', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('rotates OSP and returns new value', async () => {
    vi.mocked(authRepository.rotate).mockResolvedValue({
      osp: 'new-osp-value',
      message: 'OSP rotated',
    });

    const { result } = renderHook(() => useRotateOsp(), {
      wrapper: createWrapper(),
    });

    result.current.mutate();

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    // The use case wraps the repo response: { success: true, osp: '...' }
    expect(result.current.data?.success).toBe(true);
    expect(result.current.data?.osp).toBe('new-osp-value');
  });
});

describe('useMe', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useAuthStore.setState({
      accessToken: null,
      tokenExpiry: null,
      account: null,
      isAuthenticated: false,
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
