import { AuthRepository } from '@/domain/repositories/AuthRepository';
import { useAuthStore } from '@/presentation/stores/authStore';

export const logoutUseCase = (authRepository: AuthRepository) => {
  return async (): Promise<void> => {
    try {
      await authRepository.logout();
    } catch {
      // Continue with local logout even if server fails
    }

    useAuthStore.getState().logout();
  };
};
