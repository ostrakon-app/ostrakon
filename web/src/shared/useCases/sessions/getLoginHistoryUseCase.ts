import { LoginHistoryPage } from '@/domain/entities/Session';
import { SessionRepository } from '@/domain/repositories/SessionRepository';

export const getLoginHistoryUseCase = (sessionRepository: SessionRepository) => {
  return async (cursor?: string): Promise<LoginHistoryPage> => {
    return sessionRepository.getLoginHistory(cursor);
  };
};
