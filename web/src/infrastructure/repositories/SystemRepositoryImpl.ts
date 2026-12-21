import { SystemFeatures } from '../../domain/entities/SystemFeatures';
import { SystemInfo } from '../../domain/entities/SystemInfo';
import { SystemRepository } from '../../domain/repositories/SystemRepository';
import { systemApi } from '../api/systemApi';

export class SystemRepositoryImpl implements SystemRepository {
  async getInfo(): Promise<SystemInfo> {
    return systemApi.info();
  }

  async getFeatures(): Promise<SystemFeatures> {
    return systemApi.features();
  }
}

export const systemRepository = new SystemRepositoryImpl();
