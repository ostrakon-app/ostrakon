// How a failed auth call looks to the user. Derived from what httpClient throws:
// an HttpError carries `status` and optional `data`; a transport failure
// (offline, DNS, CORS, timeout, proxy cut) is a bare TypeError/DOMException
// with no status.
export type AuthErrorKind =
  | 'rejected'
  | 'unavailable'
  | 'rateLimited'
  | 'usernameTaken'
  | 'registrationConflict'
  | 'invalidUsername'
  | 'usernameReserved'
  | 'invalidEmail'
  | 'invalidPassword'
  | 'signupDisabled';

export const classifyAuthError = (err: unknown): AuthErrorKind => {
  const httpErr = err as { status?: unknown; data?: Record<string, unknown> } | null;
  const status = httpErr?.status;
  if (typeof status !== 'number') return 'unavailable';
  if (status === 429) return 'rateLimited';
  if (status >= 500) return 'unavailable';

  const code = typeof httpErr?.data?.error === 'string' ? httpErr.data.error : '';
  if (status === 409) {
    if (code === 'username_taken') return 'usernameTaken';
    if (code === 'registration_conflict') return 'registrationConflict';
  }
  if (status === 400) {
    if (code === 'invalid_username') return 'invalidUsername';
    if (code === 'username_reserved') return 'usernameReserved';
    if (code === 'invalid_email') return 'invalidEmail';
    if (code === 'invalid_password') return 'invalidPassword';
  }
  if (status === 403 && code === 'registration_disabled') return 'signupDisabled';

  return 'rejected';
};
