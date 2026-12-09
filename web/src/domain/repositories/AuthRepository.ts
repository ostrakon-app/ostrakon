import {
  LoginResponse,
  RegisterResponse,
  ChangePasswordResponse,
  DeleteAccountRequest,
  AccountResponse,
} from '../entities/Account';

export interface AuthRepository {
  register(username: string, email: string, password: string): Promise<RegisterResponse>;
  login(identifier: string, password: string): Promise<LoginResponse>;
  logout(): Promise<void>;
  changePassword(currentPassword: string, newPassword: string): Promise<ChangePasswordResponse>;
  getMe(): Promise<AccountResponse>;
  deleteAccount(confirmation: DeleteAccountRequest): Promise<void>;
  // An empty string clears the display name.
  updateDisplayName(displayName: string): Promise<AccountResponse>;
}
