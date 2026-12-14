// Error codes the API puts in the query string of the redirects after an OIDC
// flow. Only these codes reach the UI; anything else, forged or not, shows the
// generic message and the raw value is never rendered.
export const LOGIN_ERROR_CODES = [
  'oidc_failed',
  'oidc_signup_disabled',
  'oidc_email_required',
  'registration_conflict',
] as const;

export const SETTINGS_ERROR_CODES = [
  'oidc_failed',
  'oidc_already_linked',
  'oidc_provider_already_linked',
  'oidc_stepup_failed',
] as const;

// i18n key (namespace `common`) of a redirect error code.
export const toMessageKey = (code: string | null, allowed: readonly string[]): string =>
  code !== null && allowed.includes(code) ? `auth.oidc.errors.${code}` : 'auth.oidc.errors.generic';

// What a failed link, unlink, step-up or first-password call means for the UI.
export type OidcActionError =
  | 'invalid_credentials'
  | 'stepup_required'
  | 'last_login_method'
  | 'unavailable'
  | 'failed';

export const classifyOidcActionError = (err: unknown): OidcActionError => {
  const { status, data } = (err ?? {}) as { status?: number; data?: Record<string, unknown> };
  const code = typeof data?.error === 'string' ? data.error : '';
  if (status === 403 && code === 'invalid_credentials') return 'invalid_credentials';
  if (status === 403 && code === 'stepup_required') return 'stepup_required';
  if (status === 409 && code === 'last_login_method') return 'last_login_method';
  if (status === 502 || status === 503) return 'unavailable';
  return 'failed';
};
