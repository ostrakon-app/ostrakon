import { SessionRepository } from '@/domain/repositories/SessionRepository';

export const revokeSessionUseCase = (sessionRepository: SessionRepository) => {
  return async (id: string): Promise<void> => {
    await sessionRepository.revoke(id);
  };
};
