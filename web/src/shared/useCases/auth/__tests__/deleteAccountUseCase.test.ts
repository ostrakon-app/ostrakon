import { AuthRepository } from '@/domain/repositories/AuthRepository';
import type { HttpError } from '@/infrastructure/api/httpClient';
import { queryClient } from '@/presentation/providers/queryClient';
import { useAuthStore } from '@/presentation/stores/authStore';
import { deleteAccountUseCase } from '../deleteAccountUseCase';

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

const httpError = (status: number): HttpError => Object.assign(new Error('boom'), { status });

beforeEach(() => {
  vi.clearAllMocks();
  useAuthStore.setState({ accessToken: 'jwt', tokenExpiry: Date.now() + 60_000 });
  queryClient.setQueryData(['me'], { id: 'a' });
});

describe('deleteAccountUseCase', () => {
  it('clears the local auth state on 202', async () => {
    const repo = makeAuthRepo({ deleteAccount: vi.fn().mockResolvedValue(undefined) });

    const result = await deleteAccountUseCase(repo)({ password: 'my-password-123' });

    expect(repo.deleteAccount).toHaveBeenCalledWith({ password: 'my-password-123' });
    expect(result).toEqual({ success: true });
    expect(useAuthStore.getState().accessToken).toBeNull();
    expect(queryClient.getQueryData(['me'])).toBeUndefined();
  });

  it('does not trim password but trims confirmUsername', async () => {
    const repo = makeAuthRepo({ deleteAccount: vi.fn().mockResolvedValue(undefined) });

    await deleteAccountUseCase(repo)({ password: ' spaced-pass ' });
    expect(repo.deleteAccount).toHaveBeenCalledWith({ password: ' spaced-pass ' });

    await deleteAccountUseCase(repo)({ confirmUsername: '  alice\n' });
    expect(repo.deleteAccount).toHaveBeenCalledWith({ confirmUsername: 'alice' });
  });

  it('keeps the session on wrong credentials (403)', async () => {
    const repo = makeAuthRepo({ deleteAccount: vi.fn().mockRejectedValue(httpError(403)) });

    const result = await deleteAccountUseCase(repo)({ password: 'bad' });

    expect(result).toEqual({ success: false, error: 'invalid_credentials' });
    expect(useAuthStore.getState().accessToken).toBe('jwt');
    expect(queryClient.getQueryData(['me'])).toEqual({ id: 'a' });
  });

  it('reports a step-up requirement (403 stepup_required) without logging out', async () => {
    const error = Object.assign(new Error('boom'), { status: 403, data: { error: 'stepup_required' } });
    const repo = makeAuthRepo({ deleteAccount: vi.fn().mockRejectedValue(error) });

    const result = await deleteAccountUseCase(repo)({ confirmUsername: 'alice' });

    expect(result).toEqual({ success: false, error: 'stepup_required' });
    expect(useAuthStore.getState().accessToken).toBe('jwt');
  });

  it('reports a shared organization (409) without logging out', async () => {
    const repo = makeAuthRepo({ deleteAccount: vi.fn().mockRejectedValue(httpError(409)) });

    const result = await deleteAccountUseCase(repo)({ password: 'my-password-123' });

    expect(result).toEqual({ success: false, error: 'shared_tenant' });
    expect(useAuthStore.getState().accessToken).toBe('jwt');
  });

  it('reports other failures as generic', async () => {
    const repo = makeAuthRepo({ deleteAccount: vi.fn().mockRejectedValue(httpError(500)) });

    const result = await deleteAccountUseCase(repo)({ password: 'my-password-123' });

    expect(result).toEqual({ success: false, error: 'failed' });
    expect(useAuthStore.getState().accessToken).toBe('jwt');
  });
});
