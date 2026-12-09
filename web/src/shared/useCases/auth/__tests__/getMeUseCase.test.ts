import { AccountResponse } from '@/domain/entities/Account';
import { AuthRepository } from '@/domain/repositories/AuthRepository';
import { getMeUseCase } from '../getMeUseCase';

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

describe('getMeUseCase', () => {
  it('returns account data on success', async () => {
    const accountResponse: AccountResponse = {
      id: 'account-123',
      plan: 'free',
      limits: {
        maxTriggers: 5,
        rpm: 60,
        retention: '7d',
        isUnlimited: false,
      },
      createdAt: '2025-01-01T00:00:00Z',
    };
    const repo = makeAuthRepo({
      getMe: vi.fn().mockResolvedValue(accountResponse),
    });

    const getMe = getMeUseCase(repo);
    const result = await getMe();

    expect(result).toEqual(accountResponse);
    expect(result.id).toBe('account-123');
    expect(result.plan).toBe('free');
    expect(result.limits.maxTriggers).toBe(5);
  });

  it('propagates error when request fails', async () => {
    const repo = makeAuthRepo({
      getMe: vi.fn().mockRejectedValue(new Error('Unauthorized')),
    });

    const getMe = getMeUseCase(repo);

    await expect(getMe()).rejects.toThrow('Unauthorized');
  });

  it('calls getMe on the repository', async () => {
    const accountResponse: AccountResponse = {
      id: 'account-456',
      plan: 'pro',
      limits: {
        maxTriggers: 100,
        rpm: 600,
        retention: '30d',
        isUnlimited: false,
      },
      createdAt: '2025-06-15T12:00:00Z',
    };
    const repo = makeAuthRepo({
      getMe: vi.fn().mockResolvedValue(accountResponse),
    });

    const getMe = getMeUseCase(repo);
    await getMe();

    expect(repo.getMe).toHaveBeenCalledOnce();
  });
});
