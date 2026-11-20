import {
  LoginResponse,
  RegisterResponse,
  RotateResponse,
  AccountResponse,
} from '../entities/Account';

export interface AuthRepository {
  register(): Promise<RegisterResponse>;
  login(osp: string): Promise<LoginResponse>;
  logout(): Promise<void>;
  rotate(): Promise<RotateResponse>;
  getMe(): Promise<AccountResponse>;
  deleteAccount(osp: string): Promise<void>;
  // An empty string clears the display name.
  updateDisplayName(displayName: string): Promise<AccountResponse>;
}
