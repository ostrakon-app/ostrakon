import { AuthRepository } from '@/domain/repositories/AuthRepository';
import { AuthErrorKind, classifyAuthError } from './classifyAuthError';

interface RegisterResult {
  success: boolean;
  osp?: string;
  accountId?: string;
  error?: string;
  errorKind?: AuthErrorKind;
}

export const registerUseCase = (authRepository: AuthRepository) => {
  return async (): Promise<RegisterResult> => {
    try {
      const response = await authRepository.register();

      if (response.osp && response.accountId) {
        return {
          success: true,
          osp: response.osp,
          accountId: response.accountId,
        };
      }

      return { success: false, error: 'Registration failed.' };
    } catch (err) {
      return { success: false, error: 'Registration failed.', errorKind: classifyAuthError(err) };
    }
  };
};
