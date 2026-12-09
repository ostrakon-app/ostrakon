import { AuthRepository } from '@/domain/repositories/AuthRepository';
import type { HttpError } from '@/infrastructure/api/httpClient';

export type ChangePasswordError = 'invalid_credentials' | 'invalid_password' | 'failed';

interface ChangePasswordResult {
  success: boolean;
  error?: ChangePasswordError;
}

export const changePasswordUseCase = (authRepository: AuthRepository) => {
  return async (
    currentPassword: string,
    newPassword: string,
  ): Promise<ChangePasswordResult> => {
    try {
      await authRepository.changePassword(currentPassword, newPassword);
      return { success: true };
    } catch (error) {
      const { status, data } = error as HttpError;
      if (status === 401 && data?.error === 'invalid_credentials') {
        return { success: false, error: 'invalid_credentials' };
      }
      if (status === 400) return { success: false, error: 'invalid_password' };
      return { success: false, error: 'failed' };
    }
  };
};
