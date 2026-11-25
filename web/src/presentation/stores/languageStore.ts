import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import i18n from '@/shared/i18n';
import { migrateLegacyStorageKey } from '@/shared/utils/migrateStorageKey';

export type Language = 'fr' | 'en';

const LANGUAGE_KEY = 'os-language';
migrateLegacyStorageKey('bc-language', LANGUAGE_KEY);

interface LanguageState {
  language: Language;
  setLanguage: (language: Language) => void;
  initializeLanguage: () => void;
}

export const useLanguageStore = create<LanguageState>()(
  persist(
    (set, get) => ({
      language: 'en',

      setLanguage: (language: Language) => {
        i18n.changeLanguage(language);
        set({ language });
      },

      initializeLanguage: () => {
        const { language } = get();
        i18n.changeLanguage(language);
      },
    }),
    {
      name: LANGUAGE_KEY,
      partialize: (state) => ({ language: state.language }),
      onRehydrateStorage: () => (state) => {
        if (state) {
          i18n.changeLanguage(state.language);
        }
      },
    }
  )
);
