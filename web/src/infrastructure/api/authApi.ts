import {
  LoginResponse,
  RegisterResponse,
  ChangePasswordResponse,
  DeleteAccountRequest,
  AccountResponse,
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
});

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

  logout: async (): Promise<SuccessResponse> => {
    return httpClient.post<SuccessResponse>('/auth/logout');
  },

  // skipRefresh=true: a 401 here means a wrong current password, not an expired session.
  changePassword: async (
    currentPassword: string,
    newPassword: string,
  ): Promise<ChangePasswordResponse> => {
    const response = await httpClient.post<APIChangePasswordResponse>(
      '/auth/password',
      { current_password: currentPassword, new_password: newPassword },
      false,
      true,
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

  getMe: async (): Promise<AccountResponse> => {
    const response = await httpClient.get<APIAccountResponse>('/auth/me');
    return mapAccountResponse(response);
  },
};
