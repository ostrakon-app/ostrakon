import { AuthRepository } from '@/domain/repositories/AuthRepository';
import type { HttpError } from '@/infrastructure/api/httpClient';
import { changePasswordUseCase } from '../changePasswordUseCase';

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

const httpError = (status: number, data?: Record<string, unknown>): HttpError =>
  Object.assign(new Error('boom'), { status, data });

beforeEach(() => {
  vi.clearAllMocks();
});

describe('changePasswordUseCase', () => {
  it('returns success when the password is updated', async () => {
    const repo = makeAuthRepo({
      changePassword: vi.fn().mockResolvedValue({ status: 'ok' }),
    });

    const result = await changePasswordUseCase(repo)('old-password-123', 'new-password-456');

    expect(repo.changePassword).toHaveBeenCalledWith('old-password-123', 'new-password-456');
    expect(result).toEqual({ success: true });
  });

  it('maps 403 invalid_credentials to invalid_credentials', async () => {
    const repo = makeAuthRepo({
      changePassword: vi
        .fn()
        .mockRejectedValue(httpError(403, { error: 'invalid_credentials' })),
    });

    const result = await changePasswordUseCase(repo)('wrong-password', 'new-password-456');

    expect(result).toEqual({ success: false, error: 'invalid_credentials' });
  });

  it('does not read a 401 as a wrong current password', async () => {
    const repo = makeAuthRepo({
      changePassword: vi.fn().mockRejectedValue(httpError(401, { error: 'invalid_credentials' })),
    });

    const result = await changePasswordUseCase(repo)('wrong-password', 'new-password-456');

    expect(result).toEqual({ success: false, error: 'failed' });
  });

  it('maps other 401 errors (e.g. expired session) to failed', async () => {
    const repo = makeAuthRepo({
      changePassword: vi.fn().mockRejectedValue(httpError(401, { error: 'unauthorized' })),
    });

    const result = await changePasswordUseCase(repo)('old-password-123', 'new-password-456');

    expect(result).toEqual({ success: false, error: 'failed' });
  });

  it('maps 400 to invalid_password', async () => {
    const repo = makeAuthRepo({
      changePassword: vi.fn().mockRejectedValue(httpError(400)),
    });

    const result = await changePasswordUseCase(repo)('old-password-123', 'short');

    expect(result).toEqual({ success: false, error: 'invalid_password' });
  });

  it('maps other errors to failed', async () => {
    const repo = makeAuthRepo({
      changePassword: vi.fn().mockRejectedValue(httpError(500)),
    });

    const result = await changePasswordUseCase(repo)('old-password-123', 'new-password-456');

    expect(result).toEqual({ success: false, error: 'failed' });
  });

  it('maps a 403 stepup_required to its own error', async () => {
    const repo = makeAuthRepo({
      changePassword: vi.fn().mockRejectedValue(httpError(403, { error: 'stepup_required' })),
    });

    const result = await changePasswordUseCase(repo)('', 'new-password-456');

    expect(result).toEqual({ success: false, error: 'stepup_required' });
  });
});
