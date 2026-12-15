// Account entity (replaces User) - aligned with OpenAPI spec

// An OIDC identity linked to the account.
export interface OidcIdentity {
  provider: string;
  name: string;
  email?: string;
  createdAt: string;
}

// A login provider the instance offers; the sign-in button links to startUrl.
export interface OidcProvider {
  id: string;
  name: string;
  startUrl: string;
}

// A CLI login waiting for the user's confirmation in the browser.
export interface CliConfirmRequest {
  username: string;
  displayName?: string;
  provider: string;
  client: string;
  createdAt: string;
}

export interface Account {
  id: string;
  username?: string;
  email?: string;
  hasPassword?: boolean;
  plan: string;
  limits: LimitsResponse;
  createdAt: string;
  // Optional display name shown to the members of the tenants the account
  // shares; absent when unset.
  displayName?: string;
  // Linked OIDC identities; GET /auth/me only, absent when none.
  identities?: OidcIdentity[];
}

export interface LimitsResponse {
  maxTriggers: number;
  rpm: number;
  retention: string;
  isUnlimited: boolean;
}

// Auth DTOs
export interface LoginRequest {
  identifier: string;
  password: string;
}

export interface LoginResponse {
  accessToken: string;
  refreshToken: string;
  expiresIn: number;
}

export interface RegisterRequest {
  username: string;
  email: string;
  password: string;
}

export interface RegisterResponse {
  accountId: string;
  username: string;
  email: string;
  accessToken: string;
  refreshToken: string;
  expiresIn: number;
}

export interface RefreshRequest {
  refreshToken: string;
}

export interface LogoutRequest {
  refreshToken: string;
}

export interface ChangePasswordRequest {
  currentPassword: string;
  newPassword: string;
}

export interface ChangePasswordResponse {
  status: string;
}

export interface DeleteAccountRequest {
  password?: string;
  confirmUsername?: string;
}

export interface AccountResponse {
  id: string;
  username?: string;
  email?: string;
  hasPassword?: boolean;
  plan: string;
  limits: LimitsResponse;
  createdAt: string;
  displayName?: string;
  identities?: OidcIdentity[];
}

export interface SuccessResponse {
  success: boolean;
  message: string;
}

export interface ErrorResponse {
  error: string;
  message: string;
}
