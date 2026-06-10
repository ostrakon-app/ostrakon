import React from 'react';
import { useTranslation } from 'react-i18next';
import { IntegrationGuide } from '@/presentation/components/features/IntegrationGuide';
import { SettingsSection } from '@/presentation/components/features/settings';

export const PlaygroundPage: React.FC = () => {
  const { t } = useTranslation('settings');

  return (
    <div className="flex flex-col gap-8">
      <div>
        <h1 className="text-2xl font-bold text-text-primary">{t('playground.title')}</h1>
        <p className="text-text-secondary mt-1">
          {t('playground.description')}
        </p>
      </div>

      <SettingsSection title={t('playground.guide.title')}>
        <IntegrationGuide triggerId="YOUR_TRIGGER_ID" />
      </SettingsSection>

      <SettingsSection title={t('playground.docs.title')}>
        <p className="text-text-primary text-lg font-bold">{t('playground.docs.subtitle')}</p>
        <p className="text-text-secondary text-sm mt-1 mb-4">
          {t('playground.docs.description')}
        </p>
        <a
          href="/#/docs"
          className="text-primary hover:underline text-sm"
        >
          {t('playground.docs.viewFull')}
        </a>
      </SettingsSection>
    </div>
  );
};
