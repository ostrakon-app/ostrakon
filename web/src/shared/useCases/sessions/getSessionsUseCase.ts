import { Session } from '@/domain/entities/Session';
import { SessionRepository } from '@/domain/repositories/SessionRepository';

export const getSessionsUseCase = (sessionRepository: SessionRepository) => {
  return async (): Promise<Session[]> => {
    return sessionRepository.getAll();
  };
};
