import { SystemInfo } from '../../domain/entities/SystemInfo';
import { SystemRepository } from '../../domain/repositories/SystemRepository';
import { systemApi } from '../api/systemApi';

export class SystemRepositoryImpl implements SystemRepository {
  async getInfo(): Promise<SystemInfo> {
    return systemApi.info();
  }
}

export const systemRepository = new SystemRepositoryImpl();
