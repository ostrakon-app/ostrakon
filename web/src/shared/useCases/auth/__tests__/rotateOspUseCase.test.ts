import { RotateResponse } from '@/domain/entities/Account';
import { AuthRepository } from '@/domain/repositories/AuthRepository';
import { rotateOspUseCase } from '../rotateOspUseCase';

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

describe('rotateOspUseCase', () => {
  it('returns success with new osp on valid response', async () => {
    const rotateResponse: RotateResponse = {
      osp: 'new-rotated-osp',
      message: 'OSP rotated successfully',
    };
    const repo = makeAuthRepo({
      rotate: vi.fn().mockResolvedValue(rotateResponse),
    });

    const rotate = rotateOspUseCase(repo);
    const result = await rotate();

    expect(result.success).toBe(true);
    expect(result.osp).toBe('new-rotated-osp');
  });

  it('returns failure on network error', async () => {
    const repo = makeAuthRepo({
      rotate: vi.fn().mockRejectedValue(new Error('Network error')),
    });

    const rotate = rotateOspUseCase(repo);
    const result = await rotate();

    expect(result.success).toBe(false);
    expect(result.error).toBe('Failed to rotate OSP.');
  });

  it('calls rotate on the repository', async () => {
    const rotateResponse: RotateResponse = {
      osp: 'rotated-osp',
      message: 'OK',
    };
    const repo = makeAuthRepo({
      rotate: vi.fn().mockResolvedValue(rotateResponse),
    });

    const rotate = rotateOspUseCase(repo);
    await rotate();

    expect(repo.rotate).toHaveBeenCalledOnce();
  });
});
