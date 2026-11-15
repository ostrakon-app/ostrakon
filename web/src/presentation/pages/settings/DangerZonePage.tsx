import React from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/presentation/components/ui/Button';

export const DangerZonePage: React.FC = () => {
  const { t } = useTranslation('settings');

  return (
    <div className="flex flex-col gap-8">
      <div>
        <h1 className="text-2xl font-bold text-text-primary">{t('dangerZone.title')}</h1>
        <p className="mt-1 text-text-secondary">{t('dangerZone.description')}</p>
      </div>

      <div className="flex flex-col gap-2.5 rounded-lg border border-error bg-surface p-4">
        <p className="font-semibold text-text-primary">{t('dangerZone.deleteAccount.whatHappens')}</p>
        <ul className="flex flex-col gap-1 text-sm text-error">
          <li>{t('dangerZone.deleteAccount.triggersDeleted')}</li>
          <li>{t('dangerZone.deleteAccount.apiKeysRevoked')}</li>
          <li>{t('dangerZone.deleteAccount.eventsDeleted')}</li>
          <li>{t('dangerZone.deleteAccount.sharedAccessLost')}</li>
        </ul>
        <Button variant="destructive" disabled className="self-start">
          {t('dangerZone.deleteAccount.deleteButton')}
        </Button>
        <p className="text-xs text-text-muted">{t('dangerZone.deleteAccount.comingSoon')}</p>
      </div>
    </div>
  );
};
