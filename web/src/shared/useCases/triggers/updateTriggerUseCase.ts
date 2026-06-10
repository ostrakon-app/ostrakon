import { Trigger, UpdateTriggerRequest } from '@/domain/entities/Trigger';
import { TriggerRepository } from '@/domain/repositories/TriggerRepository';

export const updateTriggerUseCase = (triggerRepository: TriggerRepository) => {
  return async (id: string, data: UpdateTriggerRequest): Promise<Trigger> => {
    return triggerRepository.update(id, data);
  };
};
