import React from 'react';
import { useTranslation } from 'react-i18next';

interface StatsErrorBarProps {
  message: string;
  onRetry: () => void;
}

/** The list rendered but its stats did not load: an alert with a retry, above the list. */
export const StatsErrorBar: React.FC<StatsErrorBarProps> = ({ message, onRetry }) => {
  const { t } = useTranslation('common');

  return (
    <div
      role="alert"
      className="border-error/40 bg-error/10 text-error flex items-center gap-3 rounded-lg border px-3 py-2 text-xs"
    >
      <span className="flex-1">{message}</span>
      <button
        type="button"
        onClick={onRetry}
        className="focus-visible:ring-error rounded font-medium underline outline-none focus-visible:ring-2"
      >
        {t('errorState.retry')}
      </button>
    </div>
  );
};
