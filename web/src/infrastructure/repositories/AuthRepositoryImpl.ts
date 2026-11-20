import {
  LoginResponse,
  RegisterResponse,
  RotateResponse,
  AccountResponse,
} from '../../domain/entities/Account';
import { AuthRepository } from '../../domain/repositories/AuthRepository';
import { authApi } from '../api/authApi';

export class AuthRepositoryImpl implements AuthRepository {
  async register(): Promise<RegisterResponse> {
    return authApi.register();
  }

  async login(osp: string): Promise<LoginResponse> {
    return authApi.login(osp);
  }

  async logout(): Promise<void> {
    await authApi.logout();
  }

  async rotate(): Promise<RotateResponse> {
    return authApi.rotate();
  }

  async getMe(): Promise<AccountResponse> {
    return authApi.getMe();
  }

  async deleteAccount(osp: string): Promise<void> {
    await authApi.deleteAccount(osp);
  }

  async updateDisplayName(displayName: string): Promise<AccountResponse> {
    return authApi.updateDisplayName(displayName);
  }
}

export const authRepository = new AuthRepositoryImpl();
