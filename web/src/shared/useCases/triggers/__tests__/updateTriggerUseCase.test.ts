import { Trigger, UpdateTriggerRequest } from '@/domain/entities/Trigger';
import { TriggerRepository } from '@/domain/repositories/TriggerRepository';
import { updateTriggerUseCase } from '../updateTriggerUseCase';

const mockTrigger: Trigger = {
  id: 'trigger-1',
  name: 'Updated Trigger',
  slug: 'updated-trigger',
  color: '#00ff00',
  description: 'Updated description',
  tags: ['updated'],
  accountId: 'account-1',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: true,
  eventMode: 'batch',
  maxBatchSize: 50,
  totalEvents: 10,
  groupId: null,
};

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

describe('updateTriggerUseCase', () => {
  it('updates a trigger and returns the updated entity', async () => {
    const data: UpdateTriggerRequest = { name: 'Updated Trigger' };
    const repo = makeTriggerRepo({
      update: vi.fn().mockResolvedValue(mockTrigger),
    });

    const update = updateTriggerUseCase(repo);
    const result = await update('trigger-1', data);

    expect(result).toEqual(mockTrigger);
    expect(repo.update).toHaveBeenCalledWith('trigger-1', data);
    expect(repo.update).toHaveBeenCalledTimes(1);
  });

  it('updates only color field', async () => {
    const data: UpdateTriggerRequest = { color: '#0000ff' };
    const updatedTrigger: Trigger = { ...mockTrigger, color: '#0000ff' };
    const repo = makeTriggerRepo({
      update: vi.fn().mockResolvedValue(updatedTrigger),
    });

    const update = updateTriggerUseCase(repo);
    const result = await update('trigger-1', data);

    expect(result.color).toBe('#0000ff');
    expect(repo.update).toHaveBeenCalledWith('trigger-1', data);
  });

  it('updates group_id to null', async () => {
    const data: UpdateTriggerRequest = { group_id: null };
    const updatedTrigger: Trigger = { ...mockTrigger, groupId: null };
    const repo = makeTriggerRepo({
      update: vi.fn().mockResolvedValue(updatedTrigger),
    });

    const update = updateTriggerUseCase(repo);
    const result = await update('trigger-1', data);

    expect(result.groupId).toBeNull();
    expect(repo.update).toHaveBeenCalledWith('trigger-1', data);
  });

  it('propagates error when repository fails', async () => {
    const repo = makeTriggerRepo({
      update: vi.fn().mockRejectedValue(new Error('Not found')),
    });

    const update = updateTriggerUseCase(repo);
    await expect(update('nonexistent', { name: 'X' })).rejects.toThrow('Not found');
    expect(repo.update).toHaveBeenCalledTimes(1);
  });

  it('propagates error for invalid trigger id', async () => {
    const repo = makeTriggerRepo({
      update: vi.fn().mockRejectedValue(new Error('Invalid ID')),
    });

    const update = updateTriggerUseCase(repo);
    await expect(update('', { name: 'X' })).rejects.toThrow('Invalid ID');
  });
});
