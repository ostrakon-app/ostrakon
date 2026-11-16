import { AuthRepository } from '@/domain/repositories/AuthRepository';
import { useAuthStore } from '@/presentation/stores/authStore';
import { logoutUseCase } from '../logoutUseCase';

vi.mock('@/presentation/stores/authStore', () => ({
  useAuthStore: { getState: vi.fn() },
}));

const makeAuthRepo = (overrides: Partial<AuthRepository> = {}): AuthRepository => ({
  register: vi.fn(),
  login: vi.fn(),
  logout: vi.fn(),
  rotate: vi.fn(),
  getMe: vi.fn(),
  deleteAccount: vi.fn(),
  ...overrides,
});

const mockStoreState = (state: { logout: ReturnType<typeof vi.fn> }) => {
  (useAuthStore.getState as ReturnType<typeof vi.fn>).mockReturnValue(state);
};

beforeEach(() => {
  vi.clearAllMocks();
});

describe('logoutUseCase', () => {
  it('calls server logout and local logout', async () => {
    const localLogout = vi.fn();
    const repo = makeAuthRepo({
      logout: vi.fn().mockResolvedValue(undefined),
    });
    mockStoreState({ logout: localLogout });

    const logout = logoutUseCase(repo);
    await logout();

    expect(repo.logout).toHaveBeenCalledWith();
    expect(localLogout).toHaveBeenCalled();
  });

  it('continues with local logout when server logout fails', async () => {
    const localLogout = vi.fn();
    const repo = makeAuthRepo({
      logout: vi.fn().mockRejectedValue(new Error('Server error')),
    });
    mockStoreState({ logout: localLogout });

    const logout = logoutUseCase(repo);
    await logout();

    expect(repo.logout).toHaveBeenCalledWith();
    expect(localLogout).toHaveBeenCalled();
  });
});
