import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import { getThemeById, applyTheme, DEFAULT_THEME_ID } from '@/shared/themes';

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
      name: 'bc-theme',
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
