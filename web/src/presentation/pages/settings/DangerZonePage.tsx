import React from 'react';
import { useTranslation } from 'react-i18next';
import { SettingsSection } from '@/presentation/components/features/settings';
import { Button } from '@/presentation/components/ui/Button';

export const DangerZonePage: React.FC = () => {
  const { t } = useTranslation('settings');

  return (
    <div className="flex flex-col gap-8">
      <div>
        <h1 className="text-2xl font-bold text-text-primary">{t('dangerZone.title')}</h1>
        <p className="text-text-secondary mt-1">
          {t('dangerZone.description')}
        </p>
      </div>

      <SettingsSection
        title={t('dangerZone.deleteAccount.title')}
        variant="danger"
        description={t('dangerZone.deleteAccount.description')}
      >
        <div className="flex flex-col gap-4">
          <div className="flex flex-col gap-2">
            <p className="text-text-primary font-medium">{t('dangerZone.deleteAccount.whatHappens')}</p>
            <ul className="text-error/80 text-sm list-disc list-inside space-y-1">
              <li>{t('dangerZone.deleteAccount.triggersDeleted')}</li>
              <li>{t('dangerZone.deleteAccount.apiKeysRevoked')}</li>
              <li>{t('dangerZone.deleteAccount.eventsDeleted')}</li>
              <li>{t('dangerZone.deleteAccount.sharedAccessLost')}</li>
            </ul>
          </div>
          <Button
            variant="danger"
            className="bg-error text-text-primary hover:bg-error/80 w-fit"
            disabled
          >
            {t('dangerZone.deleteAccount.deleteButton')}
          </Button>
          <p className="text-text-muted text-xs">
            {t('dangerZone.deleteAccount.comingSoon')}
          </p>
        </div>
      </SettingsSection>
    </div>
  );
};
