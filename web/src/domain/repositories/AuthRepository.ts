import {
  LoginResponse,
  RegisterResponse,
  RotateResponse,
  AccountResponse,
} from '../entities/Account';

export interface AuthRepository {
  register(): Promise<RegisterResponse>;
  login(osp: string): Promise<LoginResponse>;
  refresh(): Promise<LoginResponse>;
  logout(): Promise<void>;
  rotate(): Promise<RotateResponse>;
  getMe(): Promise<AccountResponse>;
}
