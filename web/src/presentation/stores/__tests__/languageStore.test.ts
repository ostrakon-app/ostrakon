import { useLanguageStore } from '../languageStore';

vi.mock('@/shared/i18n', () => ({
  default: {
    changeLanguage: vi.fn(),
  },
}));

import i18n from '@/shared/i18n';

beforeEach(() => {
  useLanguageStore.setState({ language: 'en' });
  localStorage.clear();
  vi.mocked(i18n.changeLanguage).mockClear();
});

describe('useLanguageStore', () => {
  describe('initial state', () => {
    it('has en as default language', () => {
      expect(useLanguageStore.getState().language).toBe('en');
    });
  });

  describe('setLanguage', () => {
    it('sets language to fr and calls i18n.changeLanguage', () => {
      useLanguageStore.getState().setLanguage('fr');

      expect(useLanguageStore.getState().language).toBe('fr');
      expect(i18n.changeLanguage).toHaveBeenCalledWith('fr');
    });

    it('sets language to en and calls i18n.changeLanguage', () => {
      useLanguageStore.getState().setLanguage('en');

      expect(useLanguageStore.getState().language).toBe('en');
      expect(i18n.changeLanguage).toHaveBeenCalledWith('en');
    });
  });

  describe('initializeLanguage', () => {
    it('calls i18n.changeLanguage with current language', () => {
      useLanguageStore.setState({ language: 'fr' });
      useLanguageStore.getState().initializeLanguage();

      expect(i18n.changeLanguage).toHaveBeenCalledWith('fr');
    });

    it('uses en when language is default', () => {
      useLanguageStore.getState().initializeLanguage();

      expect(i18n.changeLanguage).toHaveBeenCalledWith('en');
    });
  });
});
