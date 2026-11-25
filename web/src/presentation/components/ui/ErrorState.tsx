import { CloudOff, RotateCw } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from './Button';

interface ErrorStateProps {
  title: string;
  description?: string;
  onRetry?: () => void;
  retryLabel?: string;
  requestId?: string;
  className?: string;
}

export const ErrorState: React.FC<ErrorStateProps> = ({
  title,
  description,
  onRetry,
  retryLabel,
  requestId,
  className = '',
}) => {
  const { t } = useTranslation('common');

  return (
    <div
      className={`flex flex-col items-center gap-3 rounded-lg border border-border bg-surface px-5 py-11 text-center ${className}`}
    >
      <div className="flex size-11 items-center justify-center rounded-lg bg-error/15 text-error">
        <CloudOff className="h-5 w-5" />
      </div>
      <p className="text-lg font-bold text-text-primary">{title}</p>
      {description && <p className="max-w-md text-sm text-text-secondary">{description}</p>}
      {requestId && <div className="font-mono text-xs text-text-secondary">{requestId}</div>}
      {onRetry && (
        <div className="mt-1">
          <Button variant="primary" icon={<RotateCw className="h-4 w-4" />} onClick={onRetry}>
            {retryLabel ?? t('errorState.retry')}
          </Button>
        </div>
      )}
    </div>
  );
};
