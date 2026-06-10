import { LoginResponse } from '@/domain/entities/Account';
import { AuthRepository } from '@/domain/repositories/AuthRepository';
import { useAuthStore } from '@/presentation/stores/authStore';
import { refreshUseCase } from '../refreshUseCase';

vi.mock('@/presentation/stores/authStore', () => ({
  useAuthStore: { getState: vi.fn() },
}));

const makeAuthRepo = (overrides: Partial<AuthRepository> = {}): AuthRepository => ({
  register: vi.fn(),
  login: vi.fn(),
  refresh: vi.fn(),
  logout: vi.fn(),
  rotate: vi.fn(),
  getMe: vi.fn(),
  ...overrides,
});

const mockStoreState = (state: {
  setTokens: ReturnType<typeof vi.fn>;
  logout: ReturnType<typeof vi.fn>;
}) => {
  (useAuthStore.getState as ReturnType<typeof vi.fn>).mockReturnValue(state);
};

beforeEach(() => {
  vi.clearAllMocks();
});

describe('refreshUseCase', () => {
  it('stores new tokens on successful refresh', async () => {
    const setTokens = vi.fn();
    const refreshResponse: LoginResponse = {
      accessToken: 'new-access',
      refreshToken: 'new-refresh',
      expiresIn: 900,
    };
    const repo = makeAuthRepo({
      refresh: vi.fn().mockResolvedValue(refreshResponse),
    });
    mockStoreState({ setTokens, logout: vi.fn() });

    const refresh = refreshUseCase(repo);
    const result = await refresh();

    expect(result).toBe(true);
    expect(repo.refresh).toHaveBeenCalledWith();
    expect(setTokens).toHaveBeenCalledWith('new-access', 900);
  });

  it('calls logout and returns false on refresh failure', async () => {
    const localLogout = vi.fn();
    const repo = makeAuthRepo({
      refresh: vi.fn().mockRejectedValue(new Error('Token expired')),
    });
    mockStoreState({ setTokens: vi.fn(), logout: localLogout });

    const refresh = refreshUseCase(repo);
    const result = await refresh();

    expect(result).toBe(false);
    expect(localLogout).toHaveBeenCalled();
  });
});
