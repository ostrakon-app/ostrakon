// Where an auth flow may send the user back to: only an invitation page. The
// value comes from a query param, so it is matched as-is (never decoded): a
// scheme, `//`, a backslash, `%2f`-style escapes, dots, whitespace and control
// characters all fail the character class. Tokens are base64url (`A-Za-z0-9_-`,
// `=` padding).
const INVITATION_PATH = /^\/invitations\/[A-Za-z0-9_-]{1,128}={0,2}$/;

export const DEFAULT_AUTH_REDIRECT = '/dashboard';

export function safeRedirectPath(raw: string | null | undefined): string | null {
  return typeof raw === 'string' && INVITATION_PATH.test(raw) ? raw : null;
}

export function postAuthPath(raw: string | null | undefined): string {
  return safeRedirectPath(raw) ?? DEFAULT_AUTH_REDIRECT;
}
