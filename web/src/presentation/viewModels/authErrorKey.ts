import type { AuthErrorKind } from '../../shared/useCases/auth/classifyAuthError';

// i18n key (common namespace) for a classified auth failure.
export const authErrorKey = (flow: 'login' | 'register', kind: AuthErrorKind): string => {
  switch (kind) {
    case 'unavailable':
      return 'auth.errors.unavailable';
    case 'rateLimited':
      return 'auth.errors.rateLimited';
    case 'usernameTaken':
      return 'auth.errors.usernameTaken';
    case 'registrationConflict':
      return 'auth.errors.registrationConflict';
    case 'invalidUsername':
      return 'auth.errors.invalidUsername';
    case 'usernameReserved':
      return 'auth.errors.usernameReserved';
    case 'invalidEmail':
      return 'auth.errors.invalidEmail';
    case 'invalidPassword':
      return 'auth.errors.invalidPassword';
    case 'signupDisabled':
      return 'auth.errors.signupDisabled';
    default:
      return flow === 'login' ? 'auth.errors.loginRejected' : 'auth.errors.registerRejected';
  }
};
