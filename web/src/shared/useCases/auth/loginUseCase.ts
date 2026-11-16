import { AuthRepository } from '@/domain/repositories/AuthRepository';
import { AuthErrorKind, classifyAuthError } from './classifyAuthError';

interface LoginResult {
  success: boolean;
  accessToken?: string;
  refreshToken?: string;
  expiresIn?: number;
  error?: string;
  // Set when the call itself failed; lets the UI pick a localized message.
  errorKind?: AuthErrorKind;
}

export const loginUseCase = (authRepository: AuthRepository) => {
  return async (osp: string): Promise<LoginResult> => {
    const trimmedOsp = osp.trim();

    if (!trimmedOsp) {
      return {
        success: false,
        error: 'OSP is required.',
      };
    }

    try {
      const response = await authRepository.login(trimmedOsp);

      if (response.accessToken) {
        return {
          success: true,
          accessToken: response.accessToken,
          refreshToken: response.refreshToken,
          expiresIn: response.expiresIn,
        };
      }

      return { success: false, error: 'No token returned.' };
    } catch (err) {
      return {
        success: false,
        error: 'Login failed. Check your OSP.',
        errorKind: classifyAuthError(err),
      };
    }
  };
};
