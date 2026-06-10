import { CheckCircle2 } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { SettingsSection } from '@/presentation/components/features/settings';
import { useLanguage } from '@/presentation/hooks/useLanguage';
import { useTheme } from '@/presentation/hooks/useTheme';
import { events, track } from '@/lib/umami';
import type { Language } from '@/presentation/stores/languageStore';
import type { Theme } from '@/shared/themes';

interface ThemeCardProps {
  theme: Theme;
  isSelected: boolean;
  onSelect: () => void;
  categoryLabel: string;
}

const ThemeCard: React.FC<ThemeCardProps> = ({ theme, isSelected, onSelect, categoryLabel }) => {
  return (
    <button
      onClick={onSelect}
      className={`relative flex flex-col rounded-xl border overflow-hidden transition-all ${
        isSelected
          ? 'border-primary ring-2 ring-primary/30'
          : 'border-border hover:border-border-hover'
      }`}
    >
      {/* Color preview */}
      <div
        className="h-16 w-full flex items-end p-2 gap-1"
        style={{ backgroundColor: theme.colors.background }}
      >
        {/* Mini preview bars */}
        <div
          className="h-2.5 w-7 rounded"
          style={{ backgroundColor: theme.colors.primary }}
        />
        <div
          className="h-2.5 w-5 rounded"
          style={{ backgroundColor: theme.colors.surface }}
        />
        <div
          className="h-2.5 w-4 rounded"
          style={{ backgroundColor: theme.colors.textSecondary }}
        />
      </div>

      {/* Theme name */}
      <div className="p-2.5 bg-surface">
        <p
          className={`text-sm font-medium truncate ${
            isSelected ? 'text-primary' : 'text-text-primary'
          }`}
        >
          {theme.name}
        </p>
        <p className="text-xs text-text-secondary capitalize">
          {categoryLabel}
        </p>
      </div>

      {/* Selected indicator */}
      {isSelected && (
        <div className="absolute top-1.5 right-1.5">
          <CheckCircle2 className="w-5 h-5 text-primary bg-background rounded-full" />
        </div>
      )}
    </button>
  );
};

export const AppearancePage: React.FC = () => {
  const { t } = useTranslation(['settings', 'common']);
  const { currentTheme, setTheme: rawSetTheme, availableThemes } = useTheme();
  const { language, setLanguage: rawSetLanguage, availableLanguages } = useLanguage();

  const setTheme = (id: string) => {
    track(events.themeChange, { theme: id });
    rawSetTheme(id);
  };
  const setLanguage = (code: Language) => {
    track(events.langChange, { to: code });
    rawSetLanguage(code);
  };

  // Group themes by category
  const darkThemes = availableThemes.filter((t) => t.category === 'dark');
  const lightThemes = availableThemes.filter((t) => t.category === 'light');

  return (
    <div className="flex flex-col gap-8">
      <div>
        <h1 className="text-2xl font-bold text-text-primary">{t('settings:appearance.title')}</h1>
        <p className="text-text-secondary mt-1">
          {t('settings:appearance.description')}
        </p>
      </div>

      {/* Dark Themes */}
      <SettingsSection title={t('settings:appearance.darkThemes')}>
        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-3">
          {darkThemes.map((theme) => (
            <ThemeCard
              key={theme.id}
              theme={theme}
              isSelected={currentTheme?.id === theme.id}
              onSelect={() => setTheme(theme.id)}
              categoryLabel={t('common:theme.dark')}
            />
          ))}
        </div>
      </SettingsSection>

      {/* Light Themes */}
      <SettingsSection title={t('settings:appearance.lightThemes')}>
        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-3">
          {lightThemes.map((theme) => (
            <ThemeCard
              key={theme.id}
              theme={theme}
              isSelected={currentTheme?.id === theme.id}
              onSelect={() => setTheme(theme.id)}
              categoryLabel={t('common:theme.light')}
            />
          ))}
        </div>
      </SettingsSection>

      {/* Language */}
      <SettingsSection title={t('settings:appearance.language.title')}>
        <div className="flex w-full flex-col gap-1">
          <p className="text-text-primary text-lg font-bold">
            {t('settings:appearance.language.interfaceLanguage')}
          </p>
          <p className="text-text-secondary text-sm">
            {t('settings:appearance.language.description')}
          </p>
        </div>
        <div className="mt-4 space-y-2">
          {availableLanguages.map((lang) => (
            <button
              key={lang.code}
              onClick={() => setLanguage(lang.code)}
              className={`w-full flex items-center gap-3 p-3 rounded-lg border transition-colors ${
                language === lang.code
                  ? 'border-primary bg-primary/10'
                  : 'border-border hover:border-border-hover'
              }`}
            >
              <span className="text-2xl">{lang.flag}</span>
              <div className="text-left">
                <p
                  className={`text-sm font-medium ${
                    language === lang.code ? 'text-text-primary' : 'text-text-secondary'
                  }`}
                >
                  {lang.name}
                </p>
                {language === lang.code && (
                  <p className="text-text-muted text-xs">
                    {t('settings:appearance.language.current')}
                  </p>
                )}
              </div>
              {language === lang.code && (
                <CheckCircle2 className="w-5 h-5 text-primary ml-auto" />
              )}
            </button>
          ))}
        </div>
      </SettingsSection>
    </div>
  );
};
