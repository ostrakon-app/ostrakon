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
  return async (identifier: string, password: string): Promise<LoginResult> => {
    const trimmedIdentifier = identifier.trim();

    if (!trimmedIdentifier || !password) {
      return {
        success: false,
        error: 'Username or email and password are required.',
      };
    }

    try {
      const response = await authRepository.login(trimmedIdentifier, password);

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
        error: 'Login failed. Check your credentials.',
        errorKind: classifyAuthError(err),
      };
    }
  };
};
