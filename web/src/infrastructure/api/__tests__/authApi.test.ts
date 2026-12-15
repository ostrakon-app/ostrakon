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
    it('calls POST /auth/password (refreshable on 401) and maps response', async () => {
      mockPost.mockResolvedValue({ status: 'ok' });
      const result = await authApi.changePassword('old-password-123', 'new-password-456');

      expect(mockPost).toHaveBeenCalledWith(
        '/auth/password',
        { current_password: 'old-password-123', new_password: 'new-password-456' },
      );
      expect(result).toEqual({ status: 'ok' });
    });
  });

  describe('changePassword without a current password', () => {
    it('omits current_password so the API treats it as a first password', async () => {
      mockPost.mockResolvedValue({ status: 'ok' });
      await authApi.changePassword('', 'new-password-456');

      expect(mockPost).toHaveBeenCalledWith(
        '/auth/password',
        { new_password: 'new-password-456' },
      );
    });
  });

  describe('oidc', () => {
    it('getOidcProviders calls the public endpoint and maps start_url', async () => {
      mockGet.mockResolvedValue([{ id: 'kc', name: 'Keycloak', start_url: 'https://o.test/start' }]);

      const result = await authApi.getOidcProviders();

      expect(mockGet).toHaveBeenCalledWith('/auth/oidc/providers', true);
      expect(result).toEqual([{ id: 'kc', name: 'Keycloak', startUrl: 'https://o.test/start' }]);
    });

    it('startOidcLink sends the password, or an empty object for SSO-only accounts', async () => {
      mockPost.mockResolvedValue({ authorization_url: 'https://idp.test/auth' });

      expect(await authApi.startOidcLink('kc', 'pw-123456789')).toBe('https://idp.test/auth');
      expect(mockPost).toHaveBeenLastCalledWith('/auth/oidc/kc/link', { password: 'pw-123456789' });

      await authApi.startOidcLink('kc');
      expect(mockPost).toHaveBeenLastCalledWith('/auth/oidc/kc/link', {});
    });

    it('startOidcStepUp posts an empty JSON object and returns the URL', async () => {
      mockPost.mockResolvedValue({ authorization_url: 'https://idp.test/reauth' });

      expect(await authApi.startOidcStepUp('kc')).toBe('https://idp.test/reauth');
      expect(mockPost).toHaveBeenCalledWith('/auth/oidc/kc/stepup', {});
    });

    it('startOidcStepUp passes the return page as a query value', async () => {
      mockPost.mockResolvedValue({ authorization_url: 'https://idp.test/reauth' });

      await authApi.startOidcStepUp('kc', 'danger');
      expect(mockPost).toHaveBeenCalledWith('/auth/oidc/kc/stepup?return=danger', {});
    });

    it('unlinkOidc sends DELETE with a body, and encodes the provider id', async () => {
      mockDelete.mockResolvedValue({});

      await authApi.unlinkOidc('a/b', 'pw-123456789');
      expect(mockDelete).toHaveBeenLastCalledWith('/auth/oidc/a%2Fb/link', { body: { password: 'pw-123456789' } });

      await authApi.unlinkOidc('kc');
      expect(mockDelete).toHaveBeenLastCalledWith('/auth/oidc/kc/link', { body: {} });
    });

    it('getMe maps identities when present and leaves them out otherwise', async () => {
      const base = {
        id: 'a',
        plan: 'free',
        limits: { max_triggers: 1, rpm: 1, retention: '1d', is_unlimited: false },
        created_at: 't',
      };
      mockGet.mockResolvedValueOnce({
        ...base,
        identities: [{ provider: 'kc', name: 'Keycloak', email: 'a@b.c', created_at: 't2' }],
      });
      expect((await authApi.getMe()).identities).toEqual([
        { provider: 'kc', name: 'Keycloak', email: 'a@b.c', createdAt: 't2' },
      ]);

      mockGet.mockResolvedValueOnce(base);
      expect(await authApi.getMe()).not.toHaveProperty('identities');
    });
  });

  describe('updateMe', () => {
    it('sends only the fields that are set', async () => {
      mockPatch.mockResolvedValue({
        id: 'a',
        plan: 'free',
        limits: { max_triggers: 1, rpm: 1, retention: '1d', is_unlimited: false },
        created_at: 't',
      });

      await authApi.updateMe({ username: 'alice' });
      expect(mockPatch).toHaveBeenLastCalledWith('/auth/me', { username: 'alice' });

      await authApi.updateMe({ displayName: '' });
      expect(mockPatch).toHaveBeenLastCalledWith('/auth/me', { display_name: '' });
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

  describe('CLI login confirmation', () => {
    it('looks the request up without a token and maps the answer', async () => {
      mockPost.mockResolvedValue({
        username: 'alice',
        display_name: 'Alice',
        provider: 'Company SSO',
        client: 'ostra CLI',
        created_at: '2026-12-15T10:00:00Z',
      });

      const result = await authApi.lookupCliConfirm('abc');

      expect(mockPost).toHaveBeenCalledWith('/auth/oidc/cli/confirm/lookup', { req: 'abc' }, true);
      expect(result).toEqual({
        username: 'alice',
        displayName: 'Alice',
        provider: 'Company SSO',
        client: 'ostra CLI',
        createdAt: '2026-12-15T10:00:00Z',
      });
    });

    it('sends the decision without a token and returns the redirect', async () => {
      mockPost.mockResolvedValue({ redirect: 'http://127.0.0.1:1234/?code=c&state=s' });

      await expect(authApi.decideCliConfirm('abc', true)).resolves.toBe('http://127.0.0.1:1234/?code=c&state=s');
      expect(mockPost).toHaveBeenCalledWith('/auth/oidc/cli/confirm', { req: 'abc', approve: true }, true);

      mockPost.mockResolvedValue({ redirect: 'x' });
      await authApi.decideCliConfirm('abc', false);
      expect(mockPost).toHaveBeenLastCalledWith('/auth/oidc/cli/confirm', { req: 'abc', approve: false }, true);
    });
  });
});
