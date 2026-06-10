import {
  Trigger,
  CreateTriggerRequest,
  UpdateTriggerRequest,
} from '../../domain/entities/Trigger';
import { TriggerRepository } from '../../domain/repositories/TriggerRepository';
import { triggerApi } from '../api/triggerApi';

export class TriggerRepositoryImpl implements TriggerRepository {
  async getAll(tags?: string): Promise<Trigger[]> {
    return triggerApi.list(tags);
  }

  async getById(id: string): Promise<Trigger> {
    return triggerApi.get(id);
  }

  async create(data: CreateTriggerRequest): Promise<Trigger> {
    return triggerApi.create(data);
  }

  async update(id: string, data: UpdateTriggerRequest): Promise<Trigger> {
    return triggerApi.update(id, data);
  }

  async delete(id: string): Promise<void> {
    await triggerApi.delete(id);
  }
}

export const triggerRepository = new TriggerRepositoryImpl();
