import { describe, it, expect, vi, beforeEach } from 'vitest';
import { authApi } from '../authApi';
import { httpClient } from '../httpClient';

vi.mock('../httpClient', () => ({
  httpClient: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    patch: vi.fn(),
    delete: vi.fn(),
  },
}));

const mockPost = httpClient.post as ReturnType<typeof vi.fn>;
const mockGet = httpClient.get as ReturnType<typeof vi.fn>;
const mockDelete = httpClient.delete as ReturnType<typeof vi.fn>;
const mockPatch = httpClient.patch as ReturnType<typeof vi.fn>;

const apiLoginResponse = {
  access_token: 'at',
  refresh_token: 'rt',
  expires_in: 900,
};

const apiRegisterResponse = {
  account_id: 'acc-1',
  username: 'alice',
  email: 'alice@example.com',
  access_token: 'at',
  refresh_token: 'rt',
  expires_in: 900,
};

const apiAccountResponse = {
  id: 'acc-1',
  username: 'alice',
  email: 'alice@example.com',
  has_password: true,
  plan: 'free',
  limits: { max_triggers: 5, rpm: 100, retention: '7d', is_unlimited: false },
  created_at: '2024-01-01T00:00:00Z',
};

beforeEach(() => {
  vi.clearAllMocks();
});

describe('authApi', () => {
  describe('register', () => {
    it('calls POST /auth/register with credentials and skipAuth', async () => {
      mockPost.mockResolvedValue(apiRegisterResponse);
      const result = await authApi.register('alice', 'alice@example.com', 'correct-horse-battery');

      expect(mockPost).toHaveBeenCalledWith(
        '/auth/register',
        { username: 'alice', email: 'alice@example.com', password: 'correct-horse-battery' },
        true,
      );
      expect(result).toEqual({
        accountId: 'acc-1',
        username: 'alice',
        email: 'alice@example.com',
        accessToken: 'at',
        refreshToken: 'rt',
        expiresIn: 900,
      });
    });
  });

  describe('login', () => {
    it('calls POST /auth/login with identifier, password and skipAuth', async () => {
      mockPost.mockResolvedValue(apiLoginResponse);
      const result = await authApi.login('alice', 'correct-horse-battery');

      expect(mockPost).toHaveBeenCalledWith(
        '/auth/login',
        { identifier: 'alice', password: 'correct-horse-battery' },
        true,
      );
      expect(result).toEqual({ accessToken: 'at', refreshToken: 'rt', expiresIn: 900 });
    });
  });

  describe('logout', () => {
    it('calls POST /auth/logout without body (cookie-based)', async () => {
      mockPost.mockResolvedValue({ success: true, message: 'ok' });
      await authApi.logout();

      expect(mockPost).toHaveBeenCalledWith('/auth/logout');
    });
  });

  describe('deleteAccount', () => {
    it('calls DELETE /auth/account with password and returns the 202 payload', async () => {
      mockDelete.mockResolvedValue({ success: true, message: 'account deletion accepted' });
      const result = await authApi.deleteAccount({ password: 'my-password-123' });

      expect(mockDelete).toHaveBeenCalledWith('/auth/account', {
        body: { password: 'my-password-123' },
      });
      expect(result).toEqual({ success: true, message: 'account deletion accepted' });
    });

    it('calls DELETE /auth/account with confirm_username for passwordless accounts', async () => {
      mockDelete.mockResolvedValue({ success: true, message: 'account deletion accepted' });
      await authApi.deleteAccount({ confirmUsername: 'alice' });

      expect(mockDelete).toHaveBeenCalledWith('/auth/account', {
        body: { confirm_username: 'alice' },
      });
    });
  });

  describe('changePassword', () => {
    it('calls POST /auth/password with skipRefresh=true and maps response', async () => {
      mockPost.mockResolvedValue({ status: 'ok' });
      const result = await authApi.changePassword('old-password-123', 'new-password-456');

      expect(mockPost).toHaveBeenCalledWith(
        '/auth/password',
        { current_password: 'old-password-123', new_password: 'new-password-456' },
        false,
        true,
      );
      expect(result).toEqual({ status: 'ok' });
    });
  });

  describe('getMe', () => {
    it('calls GET /auth/me and maps snake_case to camelCase', async () => {
      mockGet.mockResolvedValue(apiAccountResponse);
      const result = await authApi.getMe();

      expect(mockGet).toHaveBeenCalledWith('/auth/me');
      expect(result).toEqual({
        id: 'acc-1',
        username: 'alice',
        email: 'alice@example.com',
        hasPassword: true,
        plan: 'free',
        limits: { maxTriggers: 5, rpm: 100, retention: '7d', isUnlimited: false },
        createdAt: '2024-01-01T00:00:00Z',
      });
    });
  });

  describe('display name', () => {
    it('maps display_name from GET /auth/me', async () => {
      mockGet.mockResolvedValue({ ...apiAccountResponse, display_name: 'Alice' });
      const result = await authApi.getMe();

      expect(result.displayName).toBe('Alice');
    });

    it('leaves displayName undefined when the API sends none', async () => {
      mockGet.mockResolvedValue(apiAccountResponse);
      const result = await authApi.getMe();

      expect(result.displayName).toBeUndefined();
    });

    it('calls PATCH /auth/me with display_name and maps the response', async () => {
      mockPatch.mockResolvedValue({ ...apiAccountResponse, display_name: 'Alice' });
      const result = await authApi.updateDisplayName('Alice');

      expect(mockPatch).toHaveBeenCalledWith('/auth/me', { display_name: 'Alice' });
      expect(result.displayName).toBe('Alice');
    });

    it('sends an empty string to clear the name', async () => {
      mockPatch.mockResolvedValue(apiAccountResponse);
      const result = await authApi.updateDisplayName('');

      expect(mockPatch).toHaveBeenCalledWith('/auth/me', { display_name: '' });
      expect(result.displayName).toBeUndefined();
    });
  });
});
