/**
 * Absolute API base URL used in copy-paste snippets.
 *
 * `VITE_API_BASE_URL` may be relative (`/api/v1`, the dev default) or absolute.
 * When absolute, keep its origin and normalise the path to `/api/v1`.
 */
export const getApiBaseUrl = (): string => {
  const envUrl = import.meta.env.VITE_API_BASE_URL as string | undefined;

  if (envUrl?.startsWith('http')) {
    return envUrl.replace(/\/api\/v1\/?$/, '') + '/api/v1';
  }

  return `${window.location.origin}/api/v1`;
};
