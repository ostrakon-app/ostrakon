import { SystemInfo } from '@/domain/entities/SystemInfo';
import { SystemRepository } from '@/domain/repositories/SystemRepository';

export const getSystemInfoUseCase = (systemRepository: SystemRepository) => {
  return async (): Promise<SystemInfo> => {
    return systemRepository.getInfo();
  };
};
