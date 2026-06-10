import { APIKey } from '@/domain/entities/ApiKey';
import { APIKeyRepository } from '@/domain/repositories/APIKeyRepository';

export const getApiKeysUseCase = (apiKeyRepository: APIKeyRepository) => {
  return async (): Promise<APIKey[]> => {
    return apiKeyRepository.getAll();
  };
};
