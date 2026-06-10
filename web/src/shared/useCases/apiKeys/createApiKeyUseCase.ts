import { APIKeyCreatedResponse, CreateAPIKeyRequest } from '@/domain/entities/ApiKey';
import { APIKeyRepository } from '@/domain/repositories/APIKeyRepository';

export const createApiKeyUseCase = (apiKeyRepository: APIKeyRepository) => {
  return async (data: CreateAPIKeyRequest): Promise<APIKeyCreatedResponse> => {
    return apiKeyRepository.create(data);
  };
};
