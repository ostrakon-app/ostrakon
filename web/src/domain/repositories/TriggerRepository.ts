import {
  Trigger,
  CreateTriggerRequest,
  UpdateTriggerRequest,
} from '../entities/Trigger';

export interface TriggerRepository {
  getAll(tags?: string, owner?: string): Promise<Trigger[]>;
  getById(id: string): Promise<Trigger>;
  create(data: CreateTriggerRequest): Promise<Trigger>;
  update(id: string, data: UpdateTriggerRequest): Promise<Trigger>;
  delete(id: string): Promise<void>;
}
