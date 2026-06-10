import { TriggerRepository } from '@/domain/repositories/TriggerRepository';

export const deleteTriggerUseCase = (triggerRepository: TriggerRepository) => {
  return async (triggerId: string): Promise<void> => {
    await triggerRepository.delete(triggerId);
  };
};
