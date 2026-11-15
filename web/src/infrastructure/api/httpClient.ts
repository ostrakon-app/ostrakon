import { useAuthStore } from '../../presentation/stores/authStore';
import { API_CONFIG } from '../../shared/constants/config';

type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';

interface RequestOptions {
  method?: HttpMethod;
  body?: unknown;
  headers?: Record<string, string>;
  skipAuth?: boolean;
}

// An HTTP error keeps its status so callers can react to a specific code
// (e.g. a 403 means lost access, not a transient failure).
export interface HttpError extends Error {
  status?: number;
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

class HttpClient {
  private baseUrl: string;
  private refreshPromise: Promise<boolean> | null = null;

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
    }

    return headers;
  }

  private async refreshToken(): Promise<boolean> {
    try {
      const response = await fetch(`${this.baseUrl}/auth/refresh`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
      });

      if (response.ok) {
        const data = await response.json();
        useAuthStore.getState().setTokens(data.access_token, data.expires_in);
        // Notify SSE clients to reconnect with new token
        window.dispatchEvent(new CustomEvent('auth:token-refreshed'));
        return true;
      }
    } catch {
      // Refresh failed
    }

    useAuthStore.getState().logout();
    return false;
  }

  private async request<T>(endpoint: string, options: RequestOptions = {}): Promise<T> {
    const { method = 'GET', body, headers = {}, skipAuth = false } = options;

    let response = await fetch(`${this.baseUrl}${endpoint}`, {
      method,
      headers: { ...this.getHeaders(skipAuth), ...headers },
      credentials: 'include',
      ...(body ? { body: JSON.stringify(body) } : {}),
    });

    // Handle 401 with token refresh (only for authenticated requests)
    if (response.status === 401 && !skipAuth) {
      // Prevent multiple concurrent refresh attempts
      if (!this.refreshPromise) {
        this.refreshPromise = this.refreshToken();
      }

      const refreshed = await this.refreshPromise;
      this.refreshPromise = null;

      if (refreshed) {
        // Retry the original request with new token
        response = await fetch(`${this.baseUrl}${endpoint}`, {
          method,
          headers: { ...this.getHeaders(skipAuth), ...headers },
          credentials: 'include',
          ...(body ? { body: JSON.stringify(body) } : {}),
        });
      } else {
        // Emit logout event for the app to handle
        window.dispatchEvent(new CustomEvent('auth:logout'));
        throw new Error('Session expired');
      }
    }

    if (!response.ok) {
      const text = await response.text().catch(() => '');
      const error = new Error(sanitizeError(text || 'Request failed')) as HttpError;
      error.status = response.status;
      throw error;
    }

    // Handle 204 No Content
    if (response.status === 204) {
      return {} as T;
    }

    return response.json();
  }

  async get<T>(endpoint: string, skipAuth: boolean = false): Promise<T> {
    return this.request<T>(endpoint, { method: 'GET', skipAuth });
  }

  async post<T>(endpoint: string, body?: unknown, skipAuth: boolean = false): Promise<T> {
    return this.request<T>(endpoint, { method: 'POST', body, skipAuth });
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
