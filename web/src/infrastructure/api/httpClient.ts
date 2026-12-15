import { getSessionGeneration, isVoluntaryLogout, useAuthStore } from '../../presentation/stores/authStore';
import { API_CONFIG } from '../../shared/constants/config';
import { CLIENT_ID_HEADER, getClientId } from './clientId';

type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';

interface RequestOptions {
  method?: HttpMethod;
  body?: unknown;
  headers?: Record<string, string>;
  skipAuth?: boolean;
  skipRefresh?: boolean;
}

// An HTTP error keeps its status so callers can react to a specific code
// (e.g. a 403 means lost access, not a transient failure).
export interface HttpError extends Error {
  status?: number;
  // Parsed JSON error body, when the server sent one (e.g. an error code).
  data?: Record<string, unknown>;
}

// Sanitize backend error responses to avoid leaking internal details
function sanitizeError(responseText: string): string {
  try {
    const json = JSON.parse(responseText);
    // Use specific error message if available
    if (json.message && typeof json.message === 'string') {
      return json.message;
    }
    if (json.error && typeof json.error === 'string') {
      return json.error.replace(/_/g, ' ').replace(/\b\w/g, (c: string) => c.toUpperCase());
    }
  } catch {
    // Not JSON — could be HTML from proxy, stack trace, etc.
  }

  // Never expose raw non-JSON responses
  return 'An unexpected error occurred';
}

function parseErrorBody(responseText: string): Record<string, unknown> | undefined {
  try {
    const json: unknown = JSON.parse(responseText);
    return json && typeof json === 'object' && !Array.isArray(json) ? (json as Record<string, unknown>) : undefined;
  } catch {
    return undefined;
  }
}

// One auth:logout notification per session-expiry episode: several concurrent
// 401s fail together and must not stack toasts/navigations. The flag resets as
// soon as a live token is seen again (login or a successful refresh).
let logoutNotified = false;

class HttpClient {
  private baseUrl: string;

  constructor(baseUrl: string) {
    this.baseUrl = baseUrl;
  }

  private getHeaders(skipAuth: boolean = false): Record<string, string> {
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
    };

    if (!skipAuth) {
      const token = useAuthStore.getState().accessToken;
      if (token) {
        headers['Authorization'] = `Bearer ${token}`;
      }
      headers[CLIENT_ID_HEADER] = getClientId();
    }

    return headers;
  }

  // Sends an authenticated request (with the 401 refresh/retry) and returns the
  // raw response once it is known to be ok.
  private async send(endpoint: string, options: RequestOptions = {}): Promise<Response> {
    const { method = 'GET', body, headers = {}, skipAuth = false, skipRefresh = false } = options;

    // The token this request is authenticated with. A 401 coming back after
    // another request already refreshed the store is stale: retry with the
    // current token instead of rotating a second time.
    const tokenUsed = useAuthStore.getState().accessToken;
    // Identity this request belongs to: if the session ends or changes while it
    // is in flight, its outcome is dropped instead of reaching the new identity.
    const generation = getSessionGeneration();
    const assertSameSession = () => {
      if (!skipAuth && generation !== getSessionGeneration()) {
        throw new Error('Session changed');
      }
    };
    if (tokenUsed) logoutNotified = false;

    let response = await fetch(`${this.baseUrl}${endpoint}`, {
      method,
      headers: { ...this.getHeaders(skipAuth), ...headers },
      credentials: 'include',
      ...(body ? { body: JSON.stringify(body) } : {}),
    });

    assertSameSession();

    // Handle 401 with token refresh (only for authenticated requests that do not
    // opt out).
    // The store owns the single in-flight refresh, so concurrent 401s and a
    // PrivateRoute/PublicShell refresh all coalesce into one POST /auth/refresh.
    if (response.status === 401 && !skipAuth && !skipRefresh) {
      const currentToken = useAuthStore.getState().accessToken;
      // The user is logging out: no refresh round-trip and no expiry notification.
      if (isVoluntaryLogout()) {
        throw new Error('Session changed');
      }
      // Signed out (no token sent, none now, no account): a straggler query that
      // fired after the session ended. Nothing to refresh, nothing to report.
      if (!tokenUsed && !currentToken && !useAuthStore.getState().account) {
        throw new Error('Session changed');
      }
      // Token changed under us: another request already refreshed (retry) or
      // logged out (session gone, fail without a second rotation).
      const refreshed =
        currentToken !== tokenUsed
          ? currentToken !== null
          : await useAuthStore.getState().attemptRefresh();

      if (refreshed) {
        // Changed identity during the refresh: do not replay A's request as B.
        assertSameSession();
        logoutNotified = false;
        // Retry the original request with new token
        response = await fetch(`${this.baseUrl}${endpoint}`, {
          method,
          headers: { ...this.getHeaders(skipAuth), ...headers },
          credentials: 'include',
          ...(body ? { body: JSON.stringify(body) } : {}),
        });
      } else {
        // The generation also moves when this very refresh failed and ended the
        // session (token null): that still has to notify. A live token under a
        // new generation is another identity: never log it out for A's failure.
        if (generation !== getSessionGeneration() && useAuthStore.getState().accessToken) {
          throw new Error('Session changed');
        }
        // Emit logout event for the app to handle, once per expiry episode.
        if (!logoutNotified) {
          logoutNotified = true;
          window.dispatchEvent(new CustomEvent('auth:logout'));
        }
        throw new Error('Session expired');
      }
    }

    if (!response.ok) {
      const text = await response.text().catch(() => '');
      const error = new Error(sanitizeError(text || 'Request failed')) as HttpError;
      error.status = response.status;
      error.data = parseErrorBody(text);
      throw error;
    }

    return response;
  }

  private async request<T>(endpoint: string, options: RequestOptions = {}): Promise<T> {
    const response = await this.send(endpoint, options);

    // Handle 204 No Content
    if (response.status === 204) {
      return {} as T;
    }

    return response.json();
  }

  // Downloads a binary/text body through the authenticated client, so the token
  // stays in the Authorization header and never in a URL.
  async getBlob(endpoint: string): Promise<{ blob: Blob; filename: string | null }> {
    const response = await this.send(endpoint, { method: 'GET' });
    const disposition = response.headers.get('Content-Disposition') ?? '';
    const match = /filename="([^"]+)"/.exec(disposition);
    return { blob: await response.blob(), filename: match ? match[1] : null };
  }

  // `onHeaders` hands the response headers to callers that need one (e.g.
  // X-Truncated on a capped list) without changing the returned body.
  async get<T>(
    endpoint: string,
    skipAuth: boolean = false,
    onHeaders?: (headers: Headers) => void,
  ): Promise<T> {
    if (!onHeaders) return this.request<T>(endpoint, { method: 'GET', skipAuth });
    const response = await this.send(endpoint, { method: 'GET', skipAuth });
    onHeaders(response.headers);
    return response.json();
  }

  async post<T>(
    endpoint: string,
    body?: unknown,
    skipAuth: boolean = false,
    skipRefresh: boolean = false,
  ): Promise<T> {
    return this.request<T>(endpoint, { method: 'POST', body, skipAuth, skipRefresh });
  }

  async put<T>(endpoint: string, body?: unknown): Promise<T> {
    return this.request<T>(endpoint, { method: 'PUT', body });
  }

  async patch<T>(endpoint: string, body?: unknown): Promise<T> {
    return this.request<T>(endpoint, { method: 'PATCH', body });
  }

  async delete<T>(endpoint: string, options?: { body?: unknown }): Promise<T> {
    return this.request<T>(endpoint, { method: 'DELETE', body: options?.body });
  }
}

export const httpClient = new HttpClient(API_CONFIG.BASE_URL);
