import {
  LoginResponse,
  RegisterResponse,
  RotateResponse,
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
  osp: string;
}

interface APIRotateResponse {
  osp: string;
  message: string;
}

interface APIAccountResponse {
  id: string;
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
  osp: api.osp,
});

const mapRotateResponse = (api: APIRotateResponse): RotateResponse => ({
  osp: api.osp,
  message: api.message,
});

const mapAccountResponse = (api: APIAccountResponse): AccountResponse => ({
  id: api.id,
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
  register: async (): Promise<RegisterResponse> => {
    const response = await httpClient.post<APIRegisterResponse>('/auth/register', undefined, true);
    return mapRegisterResponse(response);
  },

  login: async (osp: string): Promise<LoginResponse> => {
    const response = await httpClient.post<APILoginResponse>('/auth/login', { osp }, true);
    return mapLoginResponse(response);
  },

  logout: async (): Promise<SuccessResponse> => {
    return httpClient.post<SuccessResponse>('/auth/logout');
  },

  rotate: async (): Promise<RotateResponse> => {
    const response = await httpClient.post<APIRotateResponse>('/auth/rotate');
    return mapRotateResponse(response);
  },

  // Deletion is asynchronous: the API answers 202 once access is cut, the data
  // purge continues in the background. The session is already gone server-side.
  deleteAccount: async (osp: string): Promise<SuccessResponse> => {
    return httpClient.delete<SuccessResponse>('/auth/account', { body: { osp } });
  },

  // JWT only. An empty string clears the name; the API trims and validates it.
  updateDisplayName: async (displayName: string): Promise<AccountResponse> => {
    const response = await httpClient.patch<APIAccountResponse>('/auth/me', { display_name: displayName });
    return mapAccountResponse(response);
  },

  getMe: async (): Promise<AccountResponse> => {
    const response = await httpClient.get<APIAccountResponse>('/auth/me');
    return mapAccountResponse(response);
  },
};
