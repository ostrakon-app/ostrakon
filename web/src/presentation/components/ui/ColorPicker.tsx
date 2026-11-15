import React from 'react';
import { useTranslation } from 'react-i18next';

export interface ColorOption {
  value: string;
  label: string;
  hex: string;
}

interface ColorPickerProps {
  colors: readonly ColorOption[];
  value: string;
  onChange: (value: string) => void;
  className?: string;
}

export const ColorPicker: React.FC<ColorPickerProps> = ({ colors, value, onChange, className = '' }) => {
  const { t } = useTranslation('common');

  return (
    <div role="radiogroup" aria-label={t('colorPicker.label')} className={`flex gap-2 ${className}`}>
      {colors.map((color) => {
        const selected = color.value === value;
        return (
          <button
            key={color.value}
            type="button"
            role="radio"
            aria-checked={selected}
            aria-label={color.label}
            title={color.label}
            onClick={() => onChange(color.value)}
            style={{ backgroundColor: color.hex }}
            className={`size-6 rounded-full outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 focus-visible:ring-offset-background ${
              selected ? 'ring-2 ring-primary ring-offset-2 ring-offset-background' : ''
            }`}
          />
        );
      })}
    </div>
  );
};
