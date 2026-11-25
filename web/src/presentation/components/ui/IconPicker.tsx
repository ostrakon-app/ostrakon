import React from 'react';
import { useTranslation } from 'react-i18next';

export interface IconOption {
  value: string;
  label: string;
  icon: React.ReactNode;
}

interface IconPickerProps {
  icons: readonly IconOption[];
  value: string;
  onChange: (value: string) => void;
  className?: string;
}

export const IconPicker: React.FC<IconPickerProps> = ({ icons, value, onChange, className = '' }) => {
  const { t } = useTranslation('common');

  return (
    <div role="radiogroup" aria-label={t('iconPicker.label')} className={`flex flex-wrap gap-1.5 ${className}`}>
      {icons.map((item) => {
        const selected = item.value === value;
        return (
          <button
            key={item.value}
            type="button"
            role="radio"
            aria-checked={selected}
            aria-label={item.label}
            title={item.label}
            onClick={() => onChange(item.value)}
            className={`flex size-8 items-center justify-center rounded-sm border outline-none transition-colors focus-visible:ring-2 focus-visible:ring-primary ${
              selected
                ? 'border-primary bg-primary/10 text-primary-text'
                : 'border-border text-text-secondary hover:border-border-hover hover:text-text-primary'
            }`}
          >
            {item.icon}
          </button>
        );
      })}
    </div>
  );
};
