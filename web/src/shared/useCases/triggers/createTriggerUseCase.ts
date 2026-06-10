import { Trigger, CreateTriggerRequest } from '@/domain/entities/Trigger';
import { TriggerRepository } from '@/domain/repositories/TriggerRepository';

export const createTriggerUseCase = (triggerRepository: TriggerRepository) => {
  return async (data: CreateTriggerRequest): Promise<Trigger> => {
    return triggerRepository.create(data);
  };
};
