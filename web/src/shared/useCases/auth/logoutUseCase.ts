import { AuthRepository } from '@/domain/repositories/AuthRepository';
import { endSession, markVoluntaryLogout } from '@/presentation/stores/authStore';

export const logoutUseCase = (authRepository: AuthRepository) => {
  return async (): Promise<void> => {
    markVoluntaryLogout();
    try {
      await authRepository.logout();
    } catch {
      // Continue with local logout even if server fails
    }

    endSession();
  };
};
