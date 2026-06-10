import { TriggerRepository } from '@/domain/repositories/TriggerRepository';
import { deleteTriggerUseCase } from '../deleteTriggerUseCase';

const makeTriggerRepo = (overrides: Partial<TriggerRepository> = {}): TriggerRepository => ({
  getAll: vi.fn(),
  getById: vi.fn(),
  create: vi.fn(),
  update: vi.fn(),
  delete: vi.fn(),
  ...overrides,
});

beforeEach(() => {
  vi.clearAllMocks();
});

describe('deleteTriggerUseCase', () => {
  it('deletes a trigger by id', async () => {
    const repo = makeTriggerRepo({
      delete: vi.fn().mockResolvedValue(undefined),
    });

    const remove = deleteTriggerUseCase(repo);
    await remove('trigger-1');

    expect(repo.delete).toHaveBeenCalledWith('trigger-1');
    expect(repo.delete).toHaveBeenCalledTimes(1);
  });

  it('resolves without returning a value on success', async () => {
    const repo = makeTriggerRepo({
      delete: vi.fn().mockResolvedValue(undefined),
    });

    const remove = deleteTriggerUseCase(repo);
    const result = await remove('trigger-1');

    expect(result).toBeUndefined();
  });

  it('propagates error when repository fails', async () => {
    const repo = makeTriggerRepo({
      delete: vi.fn().mockRejectedValue(new Error('Not found')),
    });

    const remove = deleteTriggerUseCase(repo);
    await expect(remove('nonexistent')).rejects.toThrow('Not found');
    expect(repo.delete).toHaveBeenCalledTimes(1);
  });

  it('propagates error for empty id', async () => {
    const repo = makeTriggerRepo({
      delete: vi.fn().mockRejectedValue(new Error('Invalid ID')),
    });

    const remove = deleteTriggerUseCase(repo);
    await expect(remove('')).rejects.toThrow('Invalid ID');
  });

  it('does not call other repository methods', async () => {
    const repo = makeTriggerRepo({
      delete: vi.fn().mockResolvedValue(undefined),
    });

    const remove = deleteTriggerUseCase(repo);
    await remove('trigger-1');

    expect(repo.getAll).not.toHaveBeenCalled();
    expect(repo.getById).not.toHaveBeenCalled();
    expect(repo.create).not.toHaveBeenCalled();
    expect(repo.update).not.toHaveBeenCalled();
  });
});
