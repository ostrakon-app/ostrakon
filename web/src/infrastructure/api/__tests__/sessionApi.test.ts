import { httpClient } from '../httpClient';
import { sessionApi } from '../sessionApi';

vi.mock('../httpClient', () => ({
  httpClient: { get: vi.fn(), delete: vi.fn() },
}));

describe('sessionApi', () => {
  beforeEach(() => vi.clearAllMocks());

  it('lists sessions and maps snake_case fields', async () => {
    vi.mocked(httpClient.get).mockResolvedValue([
      {
        id: 's1',
        device: 'ua',
        ip: '1.1.1.1',
        current: true,
        created_at: 'c',
        last_seen_at: 'l',
        expires_at: 'e',
      },
    ]);

    const sessions = await sessionApi.list();

    expect(httpClient.get).toHaveBeenCalledWith('/auth/sessions');
    expect(sessions[0]).toEqual({
      id: 's1',
      device: 'ua',
      ip: '1.1.1.1',
      current: true,
      createdAt: 'c',
      lastSeenAt: 'l',
      expiresAt: 'e',
    });
  });

  it('revokes a session by id', async () => {
    vi.mocked(httpClient.delete).mockResolvedValue(undefined);

    await sessionApi.revoke('s1');

    expect(httpClient.delete).toHaveBeenCalledWith('/auth/sessions/s1');
  });

  it('encodes the session id in the revoke path', async () => {
    vi.mocked(httpClient.delete).mockResolvedValue(undefined);

    await sessionApi.revoke('a/b?c');

    expect(httpClient.delete).toHaveBeenCalledWith('/auth/sessions/a%2Fb%3Fc');
  });

  it('fetches login history with an encoded cursor', async () => {
    vi.mocked(httpClient.get).mockResolvedValue({
      events: [{ id: 'e1', event_type: 'login', success: true, ip: 'i', device: 'd', created_at: 't' }],
      next_cursor: 'n',
      has_more: true,
    });

    const page = await sessionApi.loginHistory('2026-11-14T09:12:00Z|abc');

    expect(httpClient.get).toHaveBeenCalledWith(
      '/auth/login-history?cursor=2026-11-14T09%3A12%3A00Z%7Cabc',
    );
    expect(page).toEqual({
      events: [{ id: 'e1', eventType: 'login', success: true, ip: 'i', device: 'd', createdAt: 't' }],
      nextCursor: 'n',
      hasMore: true,
    });
  });
});
