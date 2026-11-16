// How a failed auth call looks to the user. Derived from what httpClient throws:
// an HttpError carries `status`; a transport failure (offline, DNS, CORS, timeout,
// proxy cut) is a bare TypeError/DOMException with no status.
export type AuthErrorKind = 'rejected' | 'unavailable' | 'rateLimited';

export const classifyAuthError = (err: unknown): AuthErrorKind => {
  const status = (err as { status?: unknown } | null)?.status;
  if (typeof status !== 'number') return 'unavailable';
  if (status === 429) return 'rateLimited';
  if (status >= 500) return 'unavailable';
  return 'rejected';
};
