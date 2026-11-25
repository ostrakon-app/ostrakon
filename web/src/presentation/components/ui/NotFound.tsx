import { SearchX } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from './Button';

interface NotFoundProps {
  title?: string;
  description?: string;
  onBack?: () => void;
  backLabel?: string;
  onAlt?: () => void;
  altLabel?: string;
  className?: string;
}

export const NotFound: React.FC<NotFoundProps> = ({
  title,
  description,
  onBack,
  backLabel,
  onAlt,
  altLabel,
  className = '',
}) => {
  const { t } = useTranslation('common');

  return (
    <div
      className={`flex flex-col items-center gap-3 rounded-lg border border-border bg-surface px-5 py-11 text-center ${className}`}
    >
      <div className="flex size-11 items-center justify-center rounded-lg bg-surface-elevated text-text-secondary">
        <SearchX className="h-5 w-5" />
      </div>
      <div className="font-mono text-xs text-text-secondary">{t('notFound.code')}</div>
      <p className="text-lg font-bold text-text-primary">{title ?? t('notFound.title')}</p>
      {description && <p className="max-w-md text-sm text-text-secondary">{description}</p>}
      <div className="mt-1 flex flex-wrap justify-center gap-2">
        {onBack && (
          <Button variant="primary" onClick={onBack}>
            {backLabel ?? t('actions.goBack')}
          </Button>
        )}
        {onAlt && (
          <Button variant="outline" onClick={onAlt}>
            {altLabel}
          </Button>
        )}
      </div>
    </div>
  );
};
