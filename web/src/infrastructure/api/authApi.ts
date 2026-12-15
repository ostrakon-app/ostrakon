import {
  LoginResponse,
  RegisterResponse,
  ChangePasswordResponse,
  DeleteAccountRequest,
  AccountResponse,
  OidcProvider,
  CliConfirmRequest,
  SuccessResponse,
} from '../../domain/entities/Account';
import { httpClient } from './httpClient';

// API response types (snake_case from backend)
interface APILoginResponse {
  access_token: string;
  refresh_token: string;
  expires_in: number;
}

interface APIRegisterResponse {
  account_id: string;
  username: string;
  email: string;
  access_token: string;
  refresh_token: string;
  expires_in: number;
}

interface APIChangePasswordResponse {
  status: string;
}

interface APIAccountResponse {
  id: string;
  username?: string;
  email?: string;
  has_password?: boolean;
  plan: string;
  limits: {
    max_triggers: number;
    rpm: number;
    retention: string;
    is_unlimited: boolean;
  };
  created_at: string;
  display_name?: string;
  identities?: {
    provider: string;
    name: string;
    email?: string;
    created_at: string;
  }[];
}

interface APIOidcProvider {
  id: string;
  name: string;
  start_url: string;
}

interface APICliConfirmLookup {
  username: string;
  display_name?: string;
  provider: string;
  client: string;
  created_at: string;
}

interface APIAuthorizationURL {
  authorization_url: string;
}

// Mappers
const mapLoginResponse = (api: APILoginResponse): LoginResponse => ({
  accessToken: api.access_token,
  refreshToken: api.refresh_token,
  expiresIn: api.expires_in,
});

const mapRegisterResponse = (api: APIRegisterResponse): RegisterResponse => ({
  accountId: api.account_id,
  username: api.username,
  email: api.email,
  accessToken: api.access_token,
  refreshToken: api.refresh_token,
  expiresIn: api.expires_in,
});

const mapChangePasswordResponse = (api: APIChangePasswordResponse): ChangePasswordResponse => ({
  status: api.status,
});

const mapAccountResponse = (api: APIAccountResponse): AccountResponse => ({
  id: api.id,
  username: api.username,
  email: api.email,
  hasPassword: api.has_password,
  plan: api.plan,
  limits: {
    maxTriggers: api.limits.max_triggers,
    rpm: api.limits.rpm,
    retention: api.limits.retention,
    isUnlimited: api.limits.is_unlimited,
  },
  createdAt: api.created_at,
  displayName: api.display_name,
  ...(api.identities && {
    identities: api.identities.map((identity) => ({
      provider: identity.provider,
      name: identity.name,
      email: identity.email,
      createdAt: identity.created_at,
    })),
  }),
});

// Page the browser comes back to after a step-up.
export type OidcReturn = 'security' | 'danger';

const oidcPath = (id: string, action: string) => `/auth/oidc/${encodeURIComponent(id)}/${action}`;

export const authApi = {
  register: async (username: string, email: string, password: string): Promise<RegisterResponse> => {
    const response = await httpClient.post<APIRegisterResponse>(
      '/auth/register',
      { username, email, password },
      true,
    );
    return mapRegisterResponse(response);
  },

  login: async (identifier: string, password: string): Promise<LoginResponse> => {
    const response = await httpClient.post<APILoginResponse>(
      '/auth/login',
      { identifier, password },
      true,
    );
    return mapLoginResponse(response);
  },

  // The confirmation of an ostra CLI login. The browser holds no session here: the
  // API checks the cookie it set at the provider callback, so no token is sent.
  lookupCliConfirm: async (req: string): Promise<CliConfirmRequest> => {
    const response = await httpClient.post<APICliConfirmLookup>('/auth/oidc/cli/confirm/lookup', { req }, true);
    return {
      username: response.username,
      displayName: response.display_name,
      provider: response.provider,
      client: response.client,
      createdAt: response.created_at,
    };
  },

  // Returns the loopback URL of the CLI to navigate to: it carries the code, or
  // error=access_denied when cancelled.
  decideCliConfirm: async (req: string, approve: boolean): Promise<string> => {
    const response = await httpClient.post<{ redirect: string }>('/auth/oidc/cli/confirm', { req, approve }, true);
    return response.redirect;
  },

  logout: async (): Promise<SuccessResponse> => {
    return httpClient.post<SuccessResponse>('/auth/logout');
  },

  // An empty current password is omitted: an account without a password sets its
  // first one with a step-up instead, and the server ends every session.
  changePassword: async (
    currentPassword: string,
    newPassword: string,
  ): Promise<ChangePasswordResponse> => {
    const response = await httpClient.post<APIChangePasswordResponse>(
      '/auth/password',
      currentPassword === ''
        ? { new_password: newPassword }
        : { current_password: currentPassword, new_password: newPassword },
    );
    return mapChangePasswordResponse(response);
  },

  // Deletion is asynchronous: the API answers 202 once access is cut, the data
  // purge continues in the background. The session is already gone server-side.
  deleteAccount: async (confirmation: DeleteAccountRequest): Promise<SuccessResponse> => {
    const body =
      confirmation.confirmUsername !== undefined
        ? { confirm_username: confirmation.confirmUsername }
        : { password: confirmation.password };
    return httpClient.delete<SuccessResponse>('/auth/account', { body });
  },

  // JWT only. An empty string clears the name; the API trims and validates it.
  updateDisplayName: async (displayName: string): Promise<AccountResponse> => {
    const response = await httpClient.patch<APIAccountResponse>('/auth/me', {
      display_name: displayName,
    });
    return mapAccountResponse(response);
  },

  // JWT only. Only the fields that are set are sent. A username change answers
  // 409 username_taken, 400 invalid_username or username_reserved, or 429 rate_limited.
  updateMe: async (changes: { displayName?: string; username?: string }): Promise<AccountResponse> => {
    const response = await httpClient.patch<APIAccountResponse>('/auth/me', {
      ...(changes.displayName !== undefined && { display_name: changes.displayName }),
      ...(changes.username !== undefined && { username: changes.username }),
    });
    return mapAccountResponse(response);
  },

  // Public: empty when OIDC is off on the instance.
  getOidcProviders: async (): Promise<OidcProvider[]> => {
    const response = await httpClient.get<APIOidcProvider[]>('/auth/oidc/providers', true);
    return response.map((provider) => ({
      id: provider.id,
      name: provider.name,
      startUrl: provider.start_url,
    }));
  },

  // The three calls below confirm with the password (accounts that have one) or
  // a recent step-up (the body is then an empty object). A failed confirmation
  // is a 403 (invalid_credentials, stepup_required), never a 401.
  startOidcLink: async (id: string, password?: string): Promise<string> => {
    const response = await httpClient.post<APIAuthorizationURL>(
      oidcPath(id, 'link'),
      password ? { password } : {},
    );
    return response.authorization_url;
  },

  startOidcStepUp: async (id: string, returnTo?: OidcReturn): Promise<string> => {
    // The API maps the value to a fixed page; omitted means the security page.
    const query = returnTo ? `?return=${returnTo}` : '';
    const response = await httpClient.post<APIAuthorizationURL>(`${oidcPath(id, 'stepup')}${query}`, {});
    return response.authorization_url;
  },

  unlinkOidc: async (id: string, password?: string): Promise<void> => {
    await httpClient.delete(oidcPath(id, 'link'), { body: password ? { password } : {} });
  },

  getMe: async (): Promise<AccountResponse> => {
    const response = await httpClient.get<APIAccountResponse>('/auth/me');
    return mapAccountResponse(response);
  },
};
