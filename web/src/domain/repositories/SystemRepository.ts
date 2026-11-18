import { SystemInfo } from '../entities/SystemInfo';

export interface SystemRepository {
  getInfo(): Promise<SystemInfo>;
}
