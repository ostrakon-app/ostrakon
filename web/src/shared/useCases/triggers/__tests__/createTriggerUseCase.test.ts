import { Trigger, CreateTriggerRequest } from '@/domain/entities/Trigger';
import { TriggerRepository } from '@/domain/repositories/TriggerRepository';
import { createTriggerUseCase } from '../createTriggerUseCase';

const mockTrigger: Trigger = {
  id: 'trigger-1',
  name: 'My Trigger',
  slug: 'my-trigger',
  color: '#ff0000',
  description: 'A test trigger',
  tags: ['test'],
  accountId: 'account-1',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'click',
  maxBatchSize: null,
  totalEvents: 0,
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

describe('createTriggerUseCase', () => {
  it('creates a trigger and returns it', async () => {
    const request: CreateTriggerRequest = {
      name: 'My Trigger',
      color: '#ff0000',
    };
    const repo = makeTriggerRepo({
      create: vi.fn().mockResolvedValue(mockTrigger),
    });

    const create = createTriggerUseCase(repo);
    const result = await create(request);

    expect(result).toEqual(mockTrigger);
    expect(repo.create).toHaveBeenCalledWith(request);
    expect(repo.create).toHaveBeenCalledTimes(1);
  });

  it('creates a trigger with all optional fields', async () => {
    const request: CreateTriggerRequest = {
      name: 'Full Trigger',
      color: '#00ff00',
      description: 'With description',
      tags: ['tag1', 'tag2'],
      allow_public_events: true,
      event_mode: 'batch',
      max_batch_size: 100,
      group_id: 'group-1',
    };
    const fullTrigger: Trigger = { ...mockTrigger, ...request };
    const repo = makeTriggerRepo({
      create: vi.fn().mockResolvedValue(fullTrigger),
    });

    const create = createTriggerUseCase(repo);
    const result = await create(request);

    expect(result.name).toBe('Full Trigger');
    expect(repo.create).toHaveBeenCalledWith(request);
  });

  it('propagates error when repository fails', async () => {
    const repo = makeTriggerRepo({
      create: vi.fn().mockRejectedValue(new Error('Server error')),
    });

    const create = createTriggerUseCase(repo);

    await expect(create({ name: 'Fail', color: '#000' })).rejects.toThrow('Server error');
    expect(repo.create).toHaveBeenCalledTimes(1);
  });

  it('propagates error for invalid input', async () => {
    const repo = makeTriggerRepo({
      create: vi.fn().mockRejectedValue(new Error('Validation failed')),
    });

    const create = createTriggerUseCase(repo);
    await expect(create({ name: '', color: '' })).rejects.toThrow('Validation failed');
  });

  it('does not call other repository methods', async () => {
    const repo = makeTriggerRepo({
      create: vi.fn().mockResolvedValue(mockTrigger),
    });

    const create = createTriggerUseCase(repo);
    await create({ name: 'Test', color: '#fff' });

    expect(repo.getAll).not.toHaveBeenCalled();
    expect(repo.getById).not.toHaveBeenCalled();
    expect(repo.update).not.toHaveBeenCalled();
    expect(repo.delete).not.toHaveBeenCalled();
  });
});
