import { RegisterResponse } from '@/domain/entities/Account';
import { AuthRepository } from '@/domain/repositories/AuthRepository';
import { registerUseCase } from '../registerUseCase';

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
});

describe('registerUseCase', () => {
  it('returns success with tokens and profile on valid response', async () => {
    const registerResponse: RegisterResponse = {
      accountId: 'account-123',
      username: 'alice',
      email: 'alice@example.com',
      accessToken: 'at',
      refreshToken: 'rt',
      expiresIn: 900,
    };
    const repo = makeAuthRepo({
      register: vi.fn().mockResolvedValue(registerResponse),
    });

    const register = registerUseCase(repo);
    const result = await register('  alice  ', ' alice@example.com ', 'correct-horse-battery');

    expect(repo.register).toHaveBeenCalledWith(
      'alice',
      'alice@example.com',
      'correct-horse-battery',
    );
    expect(result.success).toBe(true);
    expect(result.accountId).toBe('account-123');
    expect(result.accessToken).toBe('at');
    expect(result.expiresIn).toBe(900);
  });

  it('returns failure when response has no accessToken', async () => {
    const repo = makeAuthRepo({
      register: vi.fn().mockResolvedValue({
        accountId: 'account-123',
        username: 'alice',
        email: 'alice@example.com',
        accessToken: '',
        refreshToken: '',
        expiresIn: 0,
      }),
    });

    const register = registerUseCase(repo);
    const result = await register('alice', 'alice@example.com', 'correct-horse-battery');

    expect(result.success).toBe(false);
    expect(result.error).toBe('Registration failed.');
  });

  it.each([
    [
      '409 username_taken',
      Object.assign(new Error('taken'), { status: 409, data: { error: 'username_taken' } }),
      'usernameTaken',
    ],
    [
      '409 registration_conflict',
      Object.assign(new Error('taken'), { status: 409, data: { error: 'registration_conflict' } }),
      'registrationConflict',
    ],
    [
      '400 invalid_username',
      Object.assign(new Error('bad'), { status: 400, data: { error: 'invalid_username' } }),
      'invalidUsername',
    ],
    [
      '400 username_reserved',
      Object.assign(new Error('bad'), { status: 400, data: { error: 'username_reserved' } }),
      'usernameReserved',
    ],
    [
      '400 invalid_email',
      Object.assign(new Error('bad'), { status: 400, data: { error: 'invalid_email' } }),
      'invalidEmail',
    ],
    [
      '400 invalid_password',
      Object.assign(new Error('bad'), { status: 400, data: { error: 'invalid_password' } }),
      'invalidPassword',
    ],
    [
      '403 registration_disabled',
      Object.assign(new Error('closed'), { status: 403, data: { error: 'registration_disabled' } }),
      'signupDisabled',
    ],
    ['500', Object.assign(new Error('err'), { status: 500 }), 'unavailable'],
  ])('classifies %s error', async (_name, err, expectedKind) => {
    const repo = makeAuthRepo({ register: vi.fn().mockRejectedValue(err) });
    const result = await registerUseCase(repo)('alice', 'alice@example.com', 'correct-horse-battery');

    expect(result.success).toBe(false);
    expect(result.errorKind).toBe(expectedKind);
  });
});
