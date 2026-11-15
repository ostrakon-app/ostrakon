import { Check } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { events, track } from '@/lib/umami';
import { useLanguage } from '@/presentation/hooks/useLanguage';
import { useTheme } from '@/presentation/hooks/useTheme';
import type { Language } from '@/presentation/stores/languageStore';
import type { Theme } from '@/shared/themes';

interface ThemeCardProps {
  theme: Theme;
  isSelected: boolean;
  onSelect: () => void;
}

const ThemeCard: React.FC<ThemeCardProps> = ({ theme, isSelected, onSelect }) => {
  return (
    <button
      type="button"
      onClick={onSelect}
      aria-pressed={isSelected}
      className={`flex w-48 flex-col gap-2 rounded-lg border p-2.5 text-left transition-colors ${
        isSelected ? 'border-primary' : 'border-border hover:border-border-hover'
      }`}
    >
      <div
        className="flex h-20 gap-1.5 rounded-md border border-border p-2"
        style={{ backgroundColor: theme.colors.background }}
      >
        <div className="w-1/3 rounded" style={{ backgroundColor: theme.colors.surfaceElevated }} />
        <div className="flex flex-1 flex-col gap-1.5">
          <div className="h-2.5 w-1/2 rounded" style={{ backgroundColor: theme.colors.primary }} />
          <div className="flex-1 rounded" style={{ backgroundColor: theme.colors.surface }} />
        </div>
      </div>
      <div className="flex items-center justify-between">
        <span className={`text-sm font-medium ${isSelected ? 'text-primary' : 'text-text-primary'}`}>
          {theme.name}
        </span>
        {isSelected && <Check className="size-4 text-primary" />}
      </div>
    </button>
  );
};

export const AppearancePage: React.FC = () => {
  const { t } = useTranslation('settings');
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

  return (
    <div className="flex flex-col gap-8">
      <div>
        <h1 className="text-2xl font-bold text-text-primary">{t('appearance.title')}</h1>
        <p className="mt-1 text-text-secondary">{t('appearance.description')}</p>
      </div>

      <div className="flex flex-wrap gap-3">
        {availableThemes.map((theme) => (
          <ThemeCard
            key={theme.id}
            theme={theme}
            isSelected={currentTheme?.id === theme.id}
            onSelect={() => setTheme(theme.id)}
          />
        ))}
      </div>

      <section>
        <h2 className="mb-3 px-1 text-xs font-medium uppercase tracking-widest text-text-muted">
          {t('appearance.language.title')}
        </h2>
        <div className="flex flex-wrap gap-3">
          {availableLanguages.map((lang) => {
            const selected = language === lang.code;
            return (
              <button
                key={lang.code}
                type="button"
                onClick={() => setLanguage(lang.code)}
                aria-pressed={selected}
                className={`flex w-48 items-center gap-2.5 rounded-lg border p-3 text-left transition-colors ${
                  selected ? 'border-primary' : 'border-border hover:border-border-hover'
                }`}
              >
                <span className="rounded border border-border px-1.5 py-0.5 font-mono text-xs font-semibold text-text-secondary">
                  {lang.code.toUpperCase()}
                </span>
                <span className={`flex-1 text-sm font-medium ${selected ? 'text-primary' : 'text-text-primary'}`}>
                  {lang.name}
                </span>
                {selected && <Check className="size-4 text-primary" />}
              </button>
            );
          })}
        </div>
      </section>
    </div>
  );
};
