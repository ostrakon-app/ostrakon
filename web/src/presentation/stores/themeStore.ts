import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import { getThemeById, applyTheme, DEFAULT_THEME_ID } from '@/shared/themes';

const THEME_KEY = 'os-theme';
const LEGACY_THEME_KEY = 'bc-theme';

/**
 * Moves the theme choice from the legacy `bc-theme` key to `os-theme`, once.
 * The legacy key is always removed; an unreadable or unknown theme is dropped,
 * and an existing `os-theme` is never overwritten.
 */
export const migrateLegacyThemeKey = (): void => {
  try {
    const legacy = localStorage.getItem(LEGACY_THEME_KEY);
    if (legacy === null) return;
    localStorage.removeItem(LEGACY_THEME_KEY);
    if (localStorage.getItem(THEME_KEY) !== null) return;
    const themeId: unknown = JSON.parse(legacy)?.state?.themeId;
    if (typeof themeId === 'string' && getThemeById(themeId)) {
      localStorage.setItem(THEME_KEY, JSON.stringify({ state: { themeId }, version: 0 }));
    }
  } catch {
    // malformed legacy value or storage unavailable: keep the default
  }
};

migrateLegacyThemeKey();

interface ThemeState {
  themeId: string;
  setTheme: (themeId: string) => void;
  initializeTheme: () => void;
}

export const useThemeStore = create<ThemeState>()(
  persist(
    (set, get) => ({
      themeId: DEFAULT_THEME_ID,

      setTheme: (themeId: string) => {
        const theme = getThemeById(themeId);
        if (theme) {
          applyTheme(theme);
          set({ themeId });
        }
      },

      initializeTheme: () => {
        const { themeId } = get();
        const theme = getThemeById(themeId) ?? getThemeById(DEFAULT_THEME_ID);
        if (theme) {
          applyTheme(theme);
        }
      },
    }),
    {
      name: THEME_KEY,
      partialize: (state) => ({ themeId: state.themeId }),
      onRehydrateStorage: () => (state) => {
        if (state) {
          const theme = getThemeById(state.themeId) ?? getThemeById(DEFAULT_THEME_ID);
          if (theme) {
            applyTheme(theme);
          }
        }
      },
    }
  )
);
