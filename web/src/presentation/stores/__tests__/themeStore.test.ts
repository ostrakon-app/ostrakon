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

import { getThemeById, applyTheme } from '@/shared/themes';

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
