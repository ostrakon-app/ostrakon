import { applyTheme } from '@/shared/themes';
import { useThemeStore } from '../themeStore';

vi.mock('@/shared/themes', () => ({
  getThemeById: vi.fn((id: string) => {
    if (id === 'dark' || id === 'light') {
      return { id, category: id === 'light' ? 'light' : 'dark' };
    }
    return undefined;
  }),
  applyTheme: vi.fn(),
  DEFAULT_THEME_ID: 'dark',
}));

beforeEach(() => {
  useThemeStore.setState({ themeId: 'dark' });
  vi.clearAllMocks();
});

describe('useThemeStore', () => {
  describe('initial state', () => {
    it('has dark as default theme', () => {
      expect(useThemeStore.getState().themeId).toBe('dark');
    });
  });

  describe('setTheme', () => {
    it('sets a valid theme and applies it', () => {
      useThemeStore.getState().setTheme('light');

      expect(useThemeStore.getState().themeId).toBe('light');
      expect(applyTheme).toHaveBeenCalledWith({ id: 'light', category: 'light' });
    });

    it('does not update state for an unknown theme', () => {
      useThemeStore.getState().setTheme('nonexistent');

      expect(useThemeStore.getState().themeId).toBe('dark');
      expect(applyTheme).not.toHaveBeenCalled();
    });

    it('sets dark theme and applies it', () => {
      useThemeStore.getState().setTheme('light');
      useThemeStore.getState().setTheme('dark');

      expect(useThemeStore.getState().themeId).toBe('dark');
      expect(applyTheme).toHaveBeenCalledWith({ id: 'dark', category: 'dark' });
    });
  });

  describe('initializeTheme', () => {
    it('applies the current theme on initialize', () => {
      useThemeStore.getState().initializeTheme();

      expect(applyTheme).toHaveBeenCalledWith({ id: 'dark', category: 'dark' });
    });

    it('falls back to default when themeId is unknown', () => {
      useThemeStore.setState({ themeId: 'unknown' });
      useThemeStore.getState().initializeTheme();

      expect(applyTheme).toHaveBeenCalledWith({ id: 'dark', category: 'dark' });
    });
  });
});

describe('os-theme migration', () => {
  const legacy = (themeId: unknown) =>
    JSON.stringify({ state: { themeId }, version: 0 });

  // Fresh module graph: persist hydrates from localStorage when the store is created.
  const loadStore = async () => {
    vi.resetModules();
    return import('../themeStore');
  };

  beforeEach(() => {
    localStorage.clear();
  });

  it('takes over the legacy bc-theme choice, writes os-theme and drops bc-theme', async () => {
    localStorage.setItem('bc-theme', legacy('light'));

    const { useThemeStore: store } = await loadStore();

    expect(store.getState().themeId).toBe('light');
    expect(JSON.parse(localStorage.getItem('os-theme') ?? '{}').state.themeId).toBe('light');
    expect(localStorage.getItem('bc-theme')).toBeNull();
  });

  it('defaults to dark when no key is present', async () => {
    const { useThemeStore: store } = await loadStore();

    expect(store.getState().themeId).toBe('dark');
    expect(localStorage.getItem('bc-theme')).toBeNull();
  });

  it('ignores invalid legacy values and still removes the legacy key', async () => {
    for (const raw of [legacy('solarized'), legacy(42), 'not json', '{}', 'null']) {
      localStorage.clear();
      localStorage.setItem('bc-theme', raw);

      const { useThemeStore: store } = await loadStore();

      expect(store.getState().themeId).toBe('dark');
      expect(localStorage.getItem('bc-theme')).toBeNull();
      expect(localStorage.getItem('os-theme')).toBeNull();
    }
  });

  it('keeps an existing os-theme over the legacy key', async () => {
    localStorage.setItem('os-theme', legacy('dark'));
    localStorage.setItem('bc-theme', legacy('light'));

    const { useThemeStore: store } = await loadStore();

    expect(store.getState().themeId).toBe('dark');
    expect(localStorage.getItem('bc-theme')).toBeNull();
  });

  it('persists later changes under os-theme only', async () => {
    const { useThemeStore: store } = await loadStore();

    store.getState().setTheme('light');

    expect(JSON.parse(localStorage.getItem('os-theme') ?? '{}').state.themeId).toBe('light');
    expect(localStorage.getItem('bc-theme')).toBeNull();
  });
});
