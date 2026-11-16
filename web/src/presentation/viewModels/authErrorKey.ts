import type { AuthErrorKind } from '../../shared/useCases/auth/classifyAuthError';

// i18n key (common namespace) for a classified auth failure.
export const authErrorKey = (flow: 'login' | 'register', kind: AuthErrorKind): string => {
  if (kind === 'unavailable') return 'auth.errors.unavailable';
  if (kind === 'rateLimited') return 'auth.errors.rateLimited';
  return flow === 'login' ? 'auth.errors.loginRejected' : 'auth.errors.registerRejected';
};
