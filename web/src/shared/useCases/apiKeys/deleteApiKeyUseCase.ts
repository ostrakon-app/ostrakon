import { APIKeyRepository } from '@/domain/repositories/APIKeyRepository';

export const deleteApiKeyUseCase = (apiKeyRepository: APIKeyRepository) => {
  return async (id: string): Promise<void> => {
    await apiKeyRepository.delete(id);
  };
};
