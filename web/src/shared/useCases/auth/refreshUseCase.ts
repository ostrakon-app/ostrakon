import { AuthRepository } from '@/domain/repositories/AuthRepository';
import { useAuthStore } from '@/presentation/stores/authStore';

export const refreshUseCase = (authRepository: AuthRepository) => {
  return async (): Promise<boolean> => {
    try {
      const response = await authRepository.refresh();
      useAuthStore.getState().setTokens(response.accessToken, response.expiresIn);
      return true;
    } catch {
      useAuthStore.getState().logout();
      return false;
    }
  };
};
