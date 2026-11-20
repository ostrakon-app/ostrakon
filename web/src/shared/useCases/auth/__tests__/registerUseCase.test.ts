import { RegisterResponse } from '@/domain/entities/Account';
import { AuthRepository } from '@/domain/repositories/AuthRepository';
import { registerUseCase } from '../registerUseCase';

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

describe('registerUseCase', () => {
  it('returns success with osp and accountId on valid response', async () => {
    const registerResponse: RegisterResponse = {
      accountId: 'account-123',
      osp: 'generated-osp',
    };
    const repo = makeAuthRepo({
      register: vi.fn().mockResolvedValue(registerResponse),
    });

    const register = registerUseCase(repo);
    const result = await register();

    expect(result.success).toBe(true);
    expect(result.osp).toBe('generated-osp');
    expect(result.accountId).toBe('account-123');
  });

  it('returns failure when response has no osp', async () => {
    const repo = makeAuthRepo({
      register: vi.fn().mockResolvedValue({ accountId: 'account-123', osp: '' }),
    });

    const register = registerUseCase(repo);
    const result = await register();

    expect(result.success).toBe(false);
    expect(result.error).toBe('Registration failed.');
  });

  it('returns failure when response has no accountId', async () => {
    const repo = makeAuthRepo({
      register: vi.fn().mockResolvedValue({ accountId: '', osp: 'some-osp' }),
    });

    const register = registerUseCase(repo);
    const result = await register();

    expect(result.success).toBe(false);
    expect(result.error).toBe('Registration failed.');
  });

  it('returns failure on network error', async () => {
    const repo = makeAuthRepo({
      register: vi.fn().mockRejectedValue(new Error('Network error')),
    });

    const register = registerUseCase(repo);
    const result = await register();

    expect(result.success).toBe(false);
    expect(result.error).toBe('Registration failed.');
  });
});
