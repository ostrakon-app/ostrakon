import { useLanguageStore, type Language } from '../stores/languageStore';

export const AVAILABLE_LANGUAGES: { code: Language; name: string; flag: string }[] = [
  { code: 'fr', name: 'Français', flag: '🇫🇷' },
  { code: 'en', name: 'English', flag: '🇬🇧' },
];

export const useLanguage = () => {
  const { language, setLanguage } = useLanguageStore();

  return {
    language,
    setLanguage,
    availableLanguages: AVAILABLE_LANGUAGES,
    currentLanguage: AVAILABLE_LANGUAGES.find((l) => l.code === language),
  };
};
