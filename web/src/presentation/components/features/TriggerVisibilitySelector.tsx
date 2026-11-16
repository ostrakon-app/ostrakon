import { Globe, Lock } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { TriggerVisibility } from '../../../domain/entities/Trigger';

interface TriggerVisibilitySelectorProps {
  value: TriggerVisibility;
  onChange: (value: TriggerVisibility) => void;
  /** i18n prefix of the labels in the triggers namespace, e.g. `create.visibility`. */
  keyPrefix: string;
}

const OPTIONS: { value: TriggerVisibility; icon: React.ReactNode }[] = [
  { value: 'private', icon: <Lock className="size-3.5 shrink-0" aria-hidden="true" /> },
  { value: 'public', icon: <Globe className="size-3.5 shrink-0" aria-hidden="true" /> },
];

export const TriggerVisibilitySelector: React.FC<TriggerVisibilitySelectorProps> = ({
  value,
  onChange,
  keyPrefix,
}) => {
  const { t } = useTranslation('triggers');

  return (
    <div className="flex flex-col gap-1.5">
      <div
        role="radiogroup"
        aria-label={t(`${keyPrefix}.title`)}
        className="flex gap-0.5 rounded-md border border-border bg-background p-0.5"
      >
        {OPTIONS.map((option) => (
          <button
            key={option.value}
            type="button"
            role="radio"
            aria-checked={value === option.value}
            onClick={() => onChange(option.value)}
            className={`flex min-h-6 flex-1 items-center justify-center gap-1.5 rounded-sm px-2 py-1 text-sm font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-primary ${
              value === option.value
                ? 'bg-primary text-primary-fg'
                : 'text-text-secondary hover:text-text-primary'
            }`}
          >
            {option.icon}
            {t(`${keyPrefix}.levels.${option.value}`)}
          </button>
        ))}
      </div>
      <p className="text-xs text-text-secondary">{t(`${keyPrefix}.levelsDesc.${value}`)}</p>
    </div>
  );
};
