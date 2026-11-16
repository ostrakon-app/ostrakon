import { LoginHistoryPage, Session } from '../../domain/entities/Session';
import { SessionRepository } from '../../domain/repositories/SessionRepository';
import { sessionApi } from '../api/sessionApi';

export class SessionRepositoryImpl implements SessionRepository {
  async getAll(): Promise<Session[]> {
    return sessionApi.list();
  }

  async revoke(id: string): Promise<void> {
    await sessionApi.revoke(id);
  }

  async getLoginHistory(cursor?: string): Promise<LoginHistoryPage> {
    return sessionApi.loginHistory(cursor);
  }
}

export const sessionRepository = new SessionRepositoryImpl();
