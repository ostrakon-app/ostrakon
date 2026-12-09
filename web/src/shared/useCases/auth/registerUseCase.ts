import { AuthRepository } from '@/domain/repositories/AuthRepository';
import { AuthErrorKind, classifyAuthError } from './classifyAuthError';

interface RegisterResult {
  success: boolean;
  accountId?: string;
  username?: string;
  email?: string;
  accessToken?: string;
  refreshToken?: string;
  expiresIn?: number;
  error?: string;
  errorKind?: AuthErrorKind;
}

export const registerUseCase = (authRepository: AuthRepository) => {
  return async (
    username: string,
    email: string,
    password: string,
  ): Promise<RegisterResult> => {
    const trimmedUsername = username.trim();
    const trimmedEmail = email.trim();

    if (!trimmedUsername || !trimmedEmail || !password) {
      return {
        success: false,
        error: 'Username, email, and password are required.',
      };
    }

    try {
      const response = await authRepository.register(trimmedUsername, trimmedEmail, password);

      if (response.accountId && response.accessToken) {
        return {
          success: true,
          accountId: response.accountId,
          username: response.username,
          email: response.email,
          accessToken: response.accessToken,
          refreshToken: response.refreshToken,
          expiresIn: response.expiresIn,
        };
      }

      return { success: false, error: 'Registration failed.' };
    } catch (err) {
      return {
        success: false,
        error: 'Registration failed.',
        errorKind: classifyAuthError(err),
      };
    }
  };
};
