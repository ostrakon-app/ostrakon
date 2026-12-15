import { AuthRepository } from '@/domain/repositories/AuthRepository';
import { queryClient } from '@/presentation/providers/queryClient';
import { isVoluntaryLogout, useAuthStore } from '@/presentation/stores/authStore';
import { logoutUseCase } from '../logoutUseCase';

const makeAuthRepo = (overrides: Partial<AuthRepository> = {}): AuthRepository => ({
  register: vi.fn(),
  login: vi.fn(),
  logout: vi.fn(),
  changePassword: vi.fn(),
  getMe: vi.fn(),
  deleteAccount: vi.fn(),
  updateDisplayName: vi.fn(),
  ...overrides,
});

beforeEach(() => {
  vi.clearAllMocks();
  queryClient.clear();
  useAuthStore.setState({ accessToken: 'jwt', tokenExpiry: Date.now() + 600_000 });
  queryClient.setQueryData(['me'], { id: 'a' });
  queryClient.setQueryData(['triggers', 'list'], [{ id: 't1' }]);
});

describe('logoutUseCase', () => {
  it('ends the session and clears the flag when the server call rejects', async () => {
    useAuthStore.setState({ accessToken: 'tok', tokenExpiry: Date.now() + 900_000 });
    const repo = makeAuthRepo({ logout: vi.fn().mockRejectedValue(new Error('down')) });

    await logoutUseCase(repo)();

    expect(isVoluntaryLogout()).toBe(false);
    expect(useAuthStore.getState().accessToken).toBeNull();
  });

  it('flags the logout while the server call is in flight', async () => {
    let flagged = false;
    const repo = makeAuthRepo({
      logout: vi.fn().mockImplementation(async () => {
        flagged = isVoluntaryLogout();
      }),
    });

    await logoutUseCase(repo)();

    expect(flagged).toBe(true);
    expect(isVoluntaryLogout()).toBe(false);
  });

  it('calls server logout, ends the local session and purges the cache', async () => {
    const repo = makeAuthRepo({ logout: vi.fn().mockResolvedValue(undefined) });

    await logoutUseCase(repo)();

    expect(repo.logout).toHaveBeenCalledWith();
    expect(useAuthStore.getState().accessToken).toBeNull();
    expect(queryClient.getQueryData(['me'])).toBeUndefined();
    expect(queryClient.getQueryData(['triggers', 'list'])).toBeUndefined();
  });

  it('continues with local logout when server logout fails', async () => {
    const repo = makeAuthRepo({ logout: vi.fn().mockRejectedValue(new Error('Server error')) });

    await logoutUseCase(repo)();

    expect(repo.logout).toHaveBeenCalledWith();
    expect(useAuthStore.getState().accessToken).toBeNull();
    expect(queryClient.getQueryData(['me'])).toBeUndefined();
  });
});
