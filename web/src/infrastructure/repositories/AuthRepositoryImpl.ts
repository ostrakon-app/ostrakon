import {
  LoginResponse,
  RegisterResponse,
  ChangePasswordResponse,
  DeleteAccountRequest,
  AccountResponse,
} from '../../domain/entities/Account';
import { AuthRepository } from '../../domain/repositories/AuthRepository';
import { authApi } from '../api/authApi';

export class AuthRepositoryImpl implements AuthRepository {
  async register(username: string, email: string, password: string): Promise<RegisterResponse> {
    return authApi.register(username, email, password);
  }

  async login(identifier: string, password: string): Promise<LoginResponse> {
    return authApi.login(identifier, password);
  }

  async logout(): Promise<void> {
    await authApi.logout();
  }

  async changePassword(
    currentPassword: string,
    newPassword: string,
  ): Promise<ChangePasswordResponse> {
    return authApi.changePassword(currentPassword, newPassword);
  }

  async getMe(): Promise<AccountResponse> {
    return authApi.getMe();
  }

  async deleteAccount(confirmation: DeleteAccountRequest): Promise<void> {
    await authApi.deleteAccount(confirmation);
  }

  async updateDisplayName(displayName: string): Promise<AccountResponse> {
    return authApi.updateDisplayName(displayName);
  }
}

export const authRepository = new AuthRepositoryImpl();
