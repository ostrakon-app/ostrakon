import { LoginResponse } from '@/domain/entities/Account';
import { AuthRepository } from '@/domain/repositories/AuthRepository';
import { loginUseCase } from '../loginUseCase';

const makeAuthRepo = (overrides: Partial<AuthRepository> = {}): AuthRepository => ({
  register: vi.fn(),
  login: vi.fn(),
  logout: vi.fn(),
  rotate: vi.fn(),
  getMe: vi.fn(),
  deleteAccount: vi.fn(),
  updateDisplayName: vi.fn(),
  ...overrides,
});

beforeEach(() => {
  vi.clearAllMocks();
});

describe('loginUseCase', () => {
  it('returns error for empty OSP', async () => {
    const repo = makeAuthRepo();
    const login = loginUseCase(repo);

    const result = await login('  ');
    expect(result.success).toBe(false);
    expect(result.error).toBe('OSP is required.');
    expect(repo.login).not.toHaveBeenCalled();
  });

  it('trims whitespace from OSP', async () => {
    const loginResponse: LoginResponse = {
      accessToken: 'at',
      refreshToken: 'rt',
      expiresIn: 900,
    };
    const repo = makeAuthRepo({
      login: vi.fn().mockResolvedValue(loginResponse),
    });

    const login = loginUseCase(repo);
    await login('  my-osp  ');

    expect(repo.login).toHaveBeenCalledWith('my-osp');
  });

  it('returns tokens on successful login', async () => {
    const loginResponse: LoginResponse = {
      accessToken: 'access-token',
      refreshToken: 'refresh-token',
      expiresIn: 900,
    };
    const repo = makeAuthRepo({
      login: vi.fn().mockResolvedValue(loginResponse),
    });

    const login = loginUseCase(repo);
    const result = await login('valid-osp');

    expect(result.success).toBe(true);
    expect(result.accessToken).toBe('access-token');
    expect(result.refreshToken).toBe('refresh-token');
    expect(result.expiresIn).toBe(900);
  });

  it('returns error when no token in response', async () => {
    const repo = makeAuthRepo({
      login: vi.fn().mockResolvedValue({ accessToken: null, refreshToken: null, expiresIn: 0 }),
    });

    const login = loginUseCase(repo);
    const result = await login('osp');

    expect(result.success).toBe(false);
    expect(result.error).toBe('No token returned.');
  });

  it('returns error on network failure', async () => {
    const repo = makeAuthRepo({
      login: vi.fn().mockRejectedValue(new Error('Network error')),
    });

    const login = loginUseCase(repo);
    const result = await login('osp');

    expect(result.success).toBe(false);
    expect(result.error).toBe('Login failed. Check your OSP.');
  });

  it.each([
    ['401', Object.assign(new Error('Invalid OSP'), { status: 401 }), 'rejected'],
    ['500', Object.assign(new Error('Failed'), { status: 500 }), 'unavailable'],
    ['network error', new TypeError('Failed to fetch'), 'unavailable'],
    ['429', Object.assign(new Error('Slow down'), { status: 429 }), 'rateLimited'],
  ])('classifies a %s failure', async (_name, err, kind) => {
    const repo = makeAuthRepo({ login: vi.fn().mockRejectedValue(err) });

    const result = await loginUseCase(repo)('osp');

    expect(result.success).toBe(false);
    expect(result.error).toBe('Login failed. Check your OSP.');
    expect(result.errorKind).toBe(kind);
  });
});
