import { SystemFeatures } from '@/domain/entities/SystemFeatures';
import { SystemRepository } from '@/domain/repositories/SystemRepository';

export const getSystemFeaturesUseCase = (systemRepository: SystemRepository) => {
  return async (): Promise<SystemFeatures> => {
    return systemRepository.getFeatures();
  };
};
