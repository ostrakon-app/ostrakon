import React from 'react';
import { useTranslation } from 'react-i18next';
import { useDateFormatStore, type DateFormat } from '@/presentation/stores/dateFormatStore';

export const DateFormatPage: React.FC = () => {
  const { t } = useTranslation('settings');
  const { dateFormat, setDateFormat } = useDateFormatStore();

  const DATE_FORMAT_OPTIONS: { id: DateFormat; labelKey: string; exampleKey: string }[] = [
    { id: 'relative', labelKey: 'dateFormat.options.relative', exampleKey: 'dateFormat.options.relativeExample' },
    { id: 'absolute', labelKey: 'dateFormat.options.absolute', exampleKey: 'dateFormat.options.absoluteExample' },
    { id: 'iso', labelKey: 'dateFormat.options.iso', exampleKey: 'dateFormat.options.isoExample' },
  ];

  return (
    <div className="flex flex-col gap-8">
      <div>
        <h1 className="text-2xl font-bold text-text-primary">{t('dateFormat.title')}</h1>
        <p className="mt-1 text-text-secondary">{t('dateFormat.description')}</p>
      </div>

      <div className="flex flex-col gap-2">
        {DATE_FORMAT_OPTIONS.map((option) => {
          const selected = dateFormat === option.id;
          return (
            <button
              key={option.id}
              type="button"
              onClick={() => setDateFormat(option.id)}
              aria-pressed={selected}
              className={`flex items-center justify-between gap-3 rounded-md border px-3 py-2.5 text-left transition-colors ${
                selected ? 'border-primary bg-primary/10' : 'border-border hover:border-border-hover'
              }`}
            >
              <span className={`text-sm font-medium ${selected ? 'text-text-primary' : 'text-text-secondary'}`}>
                {t(option.labelKey)}
              </span>
              <span className="font-mono text-xs text-text-secondary">{t(option.exampleKey)}</span>
            </button>
          );
        })}
      </div>
    </div>
  );
};
