import { CreateEventRequest } from '@/domain/entities/Trigger';
import { PublicTriggerRepository } from '@/domain/repositories/PublicTriggerRepository';

export const createPublicEventUseCase = (
  publicTriggerRepository: PublicTriggerRepository
) => {
  return async (triggerId: string, data?: CreateEventRequest): Promise<void> => {
    return publicTriggerRepository.createEvent(triggerId, data);
  };
};
