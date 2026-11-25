vi.mock('@/shared/i18n', () => ({ default: { changeLanguage: vi.fn() } }));

// Fresh module graph per test: persist hydrates from localStorage when a store is created.
const fresh = () => vi.resetModules();

const account = { id: 'acc-1', email: 'a@example.test', plan: 'free' };

describe('persisted store keys moved from bc- to os-', () => {
  beforeEach(() => {
    localStorage.clear();
    vi.unstubAllGlobals();
  });

  it('keeps the auth session across the bc-auth to os-auth move', async () => {
    const raw = JSON.stringify({ state: { account }, version: 0 });
    localStorage.setItem('bc-auth', raw);
    // The account is persisted, the access token is not: the session is restored by the refresh cookie.
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ access_token: 'tok-1', expires_in: 900 }),
    });
    vi.stubGlobal('fetch', fetchMock);
    fresh();

    const { useAuthStore } = await import('../authStore');
    await vi.waitFor(() => expect(useAuthStore.getState().accessToken).toBe('tok-1'));

    expect(useAuthStore.getState().account).toEqual(account);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(localStorage.getItem('os-auth')).toBe(raw);
    expect(localStorage.getItem('bc-auth')).toBeNull();
  });

  it('keeps an existing os-auth over a stale bc-auth', async () => {
    const current = JSON.stringify({ state: { account }, version: 0 });
    localStorage.setItem('os-auth', current);
    localStorage.setItem('bc-auth', JSON.stringify({ state: { account: { id: 'old' } }, version: 0 }));
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({ ok: true, json: async () => ({ access_token: 't', expires_in: 900 }) }),
    );
    fresh();

    const { useAuthStore } = await import('../authStore');

    expect(useAuthStore.getState().account).toEqual(account);
    expect(localStorage.getItem('bc-auth')).toBeNull();
  });

  it('starts logged out, without throwing, on a malformed bc-auth', async () => {
    localStorage.setItem('bc-auth', '{broken');
    fresh();

    const { useAuthStore } = await import('../authStore');

    expect(useAuthStore.getState().account).toBeNull();
    expect(localStorage.getItem('bc-auth')).toBeNull();
  });

  it('takes over bc-language', async () => {
    localStorage.setItem('bc-language', JSON.stringify({ state: { language: 'fr' }, version: 0 }));
    fresh();

    const { useLanguageStore } = await import('../languageStore');

    expect(useLanguageStore.getState().language).toBe('fr');
    expect(localStorage.getItem('bc-language')).toBeNull();
    expect(JSON.parse(localStorage.getItem('os-language') ?? '{}').state.language).toBe('fr');
  });

  it('takes over bc-date-format', async () => {
    localStorage.setItem('bc-date-format', JSON.stringify({ state: { dateFormat: 'iso' }, version: 0 }));
    fresh();

    const { useDateFormatStore } = await import('../dateFormatStore');

    expect(useDateFormatStore.getState().dateFormat).toBe('iso');
    expect(localStorage.getItem('bc-date-format')).toBeNull();
  });

  it('takes over bc-workspace and keeps the choice flag', async () => {
    localStorage.setItem(
      'bc-workspace',
      JSON.stringify({ state: { activeWorkspaceId: 'org-1', chosen: true }, version: 1 }),
    );
    fresh();

    const { useWorkspaceStore } = await import('../workspaceStore');

    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe('org-1');
    expect(useWorkspaceStore.getState().chosen).toBe(true);
    expect(localStorage.getItem('bc-workspace')).toBeNull();
    expect(localStorage.getItem('os-workspace')).not.toBeNull();
  });
});
