import { AuthRepository } from '@/domain/repositories/AuthRepository';
import type { HttpError } from '@/infrastructure/api/httpClient';

export type ChangePasswordError =
  | 'invalid_credentials'
  | 'invalid_password'
  | 'stepup_required'
  | 'failed';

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
      if (status === 403 && data?.error === 'invalid_credentials') {
        return { success: false, error: 'invalid_credentials' };
      }
      // An account without a password sets its first one after a step-up.
      if (status === 403 && data?.error === 'stepup_required') {
        return { success: false, error: 'stepup_required' };
      }
      if (status === 400) return { success: false, error: 'invalid_password' };
      return { success: false, error: 'failed' };
    }
  };
};
