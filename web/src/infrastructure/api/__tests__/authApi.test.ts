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
  osp: 'my-osp-code',
};

const apiAccountResponse = {
  id: 'acc-1',
  plan: 'free',
  limits: { max_triggers: 5, rpm: 100, retention: '7d', is_unlimited: false },
  created_at: '2024-01-01T00:00:00Z',
};

beforeEach(() => {
  vi.clearAllMocks();
});

describe('authApi', () => {
  describe('register', () => {
    it('calls POST /auth/register with skipAuth', async () => {
      mockPost.mockResolvedValue(apiRegisterResponse);
      const result = await authApi.register();

      expect(mockPost).toHaveBeenCalledWith('/auth/register', undefined, true);
      expect(result).toEqual({ accountId: 'acc-1', osp: 'my-osp-code' });
    });
  });

  describe('login', () => {
    it('calls POST /auth/login with OSP and skipAuth', async () => {
      mockPost.mockResolvedValue(apiLoginResponse);
      const result = await authApi.login('my-osp');

      expect(mockPost).toHaveBeenCalledWith('/auth/login', { osp: 'my-osp' }, true);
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
    it('calls DELETE /auth/account with the OSP and returns the 202 payload', async () => {
      mockDelete.mockResolvedValue({ success: true, message: 'account deletion accepted' });
      const result = await authApi.deleteAccount('my-osp');

      expect(mockDelete).toHaveBeenCalledWith('/auth/account', { body: { osp: 'my-osp' } });
      expect(result).toEqual({ success: true, message: 'account deletion accepted' });
    });
  });

  describe('rotate', () => {
    it('calls POST /auth/rotate and maps response', async () => {
      mockPost.mockResolvedValue({ osp: 'new-osp', message: 'rotated' });
      const result = await authApi.rotate();

      expect(mockPost).toHaveBeenCalledWith('/auth/rotate');
      expect(result).toEqual({ osp: 'new-osp', message: 'rotated' });
    });
  });

  describe('getMe', () => {
    it('calls GET /auth/me and maps snake_case to camelCase', async () => {
      mockGet.mockResolvedValue(apiAccountResponse);
      const result = await authApi.getMe();

      expect(mockGet).toHaveBeenCalledWith('/auth/me');
      expect(result).toEqual({
        id: 'acc-1',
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
