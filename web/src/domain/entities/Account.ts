// Account entity (replaces User) - aligned with OpenAPI spec

export interface Account {
  id: string;
  plan: string;
  limits: LimitsResponse;
  createdAt: string;
  // Optional display name shown to the members of the tenants the account
  // shares; absent when unset.
  displayName?: string;
}

export interface LimitsResponse {
  maxTriggers: number;
  rpm: number;
  retention: string;
  isUnlimited: boolean;
}

// Auth DTOs
export interface LoginRequest {
  osp: string;
}

export interface LoginResponse {
  accessToken: string;
  refreshToken: string;
  expiresIn: number;
}

export interface RegisterResponse {
  accountId: string;
  osp: string;
}

export interface RefreshRequest {
  refreshToken: string;
}

export interface LogoutRequest {
  refreshToken: string;
}

export interface RotateResponse {
  osp: string;
  message: string;
}

export interface AccountResponse {
  id: string;
  plan: string;
  limits: LimitsResponse;
  createdAt: string;
  displayName?: string;
}

export interface SuccessResponse {
  success: boolean;
  message: string;
}

export interface ErrorResponse {
  error: string;
  message: string;
}
