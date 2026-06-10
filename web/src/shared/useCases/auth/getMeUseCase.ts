import { AccountResponse } from '@/domain/entities/Account';
import { AuthRepository } from '@/domain/repositories/AuthRepository';

export const getMeUseCase = (authRepository: AuthRepository) => {
  return async (): Promise<AccountResponse> => {
    const response = await authRepository.getMe();
    return response;
  };
};
