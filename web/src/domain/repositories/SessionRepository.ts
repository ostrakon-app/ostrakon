import { LoginHistoryPage, Session } from '../entities/Session';

export interface SessionRepository {
  getAll(): Promise<Session[]>;
  revoke(id: string): Promise<void>;
  getLoginHistory(cursor?: string): Promise<LoginHistoryPage>;
}
