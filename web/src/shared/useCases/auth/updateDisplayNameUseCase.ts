import { AccountResponse } from '@/domain/entities/Account';
import { AuthRepository } from '@/domain/repositories/AuthRepository';

export const updateDisplayNameUseCase = (authRepository: AuthRepository) => {
  return async (displayName: string): Promise<AccountResponse> => {
    return authRepository.updateDisplayName(displayName.trim());
  };
};
