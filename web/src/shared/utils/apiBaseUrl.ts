/**
 * Origin of the instance used in copy-paste snippets.
 *
 * `VITE_API_BASE_URL` may be relative (`/api/v1`, the dev default) or absolute.
 * When absolute, its origin is kept; otherwise the page origin is used.
 */
export const getApiOrigin = (): string => {
  const envUrl = import.meta.env.VITE_API_BASE_URL as string | undefined;

  if (envUrl?.startsWith('http')) {
    return envUrl.replace(/\/api\/v1\/?$/, '');
  }

  return window.location.origin;
};

/** Absolute API base URL (`<origin>/api/v1`) used in copy-paste snippets. */
export const getApiBaseUrl = (): string => `${getApiOrigin()}/api/v1`;
