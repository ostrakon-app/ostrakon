import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import i18n from '@/shared/i18n';

export type Language = 'fr' | 'en';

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
      name: 'bc-language',
      partialize: (state) => ({ language: state.language }),
      onRehydrateStorage: () => (state) => {
        if (state) {
          i18n.changeLanguage(state.language);
        }
      },
    }
  )
);
