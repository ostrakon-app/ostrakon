import React from 'react';
import { useTranslation } from 'react-i18next';
import { SettingsSection } from '@/presentation/components/features/settings';
import { useDateFormatStore, type DateFormat } from '@/presentation/stores/dateFormatStore';

export const DateFormatPage: React.FC = () => {
  const { t } = useTranslation('settings');
  const { dateFormat, setDateFormat } = useDateFormatStore();

  const DATE_FORMAT_OPTIONS: { id: DateFormat; labelKey: string; exampleKey: string }[] = [
    { id: 'relative', labelKey: 'dateFormat.options.relative', exampleKey: 'dateFormat.options.relativeExample' },
    { id: 'absolute', labelKey: 'dateFormat.options.absolute', exampleKey: 'dateFormat.options.absoluteExample' },
    { id: 'iso', labelKey: 'dateFormat.options.iso', exampleKey: '' },
  ];

  return (
    <div className="flex flex-col gap-8">
      <div>
        <h1 className="text-2xl font-bold text-text-primary">{t('dateFormat.title')}</h1>
        <p className="text-text-secondary mt-1">
          {t('dateFormat.description')}
        </p>
      </div>

      <SettingsSection title={t('dateFormat.display.title')}>
        <p className="text-text-secondary text-sm mb-4">
          {t('dateFormat.display.description')}
        </p>

        <div className="space-y-2">
          {DATE_FORMAT_OPTIONS.map((option) => (
            <button
              key={option.id}
              onClick={() => setDateFormat(option.id)}
              className={`w-full flex items-center justify-between p-3 rounded-lg border transition-colors ${
                dateFormat === option.id
                  ? 'border-primary bg-primary/10'
                  : 'border-border hover:border-border-hover'
              }`}
            >
              <span
                className={`text-sm ${
                  dateFormat === option.id ? 'text-text-primary' : 'text-text-secondary'
                }`}
              >
                {t(option.labelKey)}
              </span>
              <span className="text-xs text-text-muted font-mono">
                {option.exampleKey ? t(option.exampleKey) : '2026-01-05T14:30:00Z'}
              </span>
            </button>
          ))}
        </div>
      </SettingsSection>
    </div>
  );
};
