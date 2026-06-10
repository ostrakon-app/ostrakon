import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { SettingsSection } from '@/presentation/components/features/settings';

interface NotificationToggleProps {
  label: string;
  description: string;
  enabled: boolean;
  onChange: (enabled: boolean) => void;
  disabled?: boolean;
}

const NotificationToggle: React.FC<NotificationToggleProps> = ({
  label,
  description,
  enabled,
  onChange,
  disabled = false,
}) => {
  return (
    <div className="flex items-start justify-between gap-4 py-3">
      <div className="flex-1">
        <p className="text-text-primary text-sm font-medium">{label}</p>
        <p className="text-text-muted text-xs mt-0.5">{description}</p>
      </div>
      <button
        onClick={() => onChange(!enabled)}
        disabled={disabled}
        className={`relative inline-flex h-6 w-11 items-center rounded-full transition-colors ${
          enabled ? 'bg-primary' : 'bg-surface-hover'
        } ${disabled ? 'opacity-50 cursor-not-allowed' : ''}`}
      >
        <span
          className={`inline-block h-4 w-4 transform rounded-full bg-text-primary transition-transform ${
            enabled ? 'translate-x-6' : 'translate-x-1'
          }`}
        />
      </button>
    </div>
  );
};

export const NotificationsPage: React.FC = () => {
  const { t } = useTranslation('settings');
  const [settings, setSettings] = useState({
    triggerAlerts: true,
    weeklyDigest: false,
    securityAlerts: true,
    productUpdates: false,
  });

  const updateSetting = (key: keyof typeof settings) => (value: boolean) => {
    setSettings((prev) => ({ ...prev, [key]: value }));
  };

  return (
    <div className="flex flex-col gap-8">
      <div>
        <h1 className="text-2xl font-bold text-text-primary">{t('notifications.title')}</h1>
        <p className="text-text-secondary mt-1">
          {t('notifications.description')}
        </p>
      </div>

      {/* Email Notifications */}
      <SettingsSection title={t('notifications.email.title')}>
        <div className="flex w-full flex-col gap-1 mb-2">
          <p className="text-text-primary text-lg font-bold">{t('notifications.email.subtitle')}</p>
          <p className="text-text-secondary text-sm">
            {t('notifications.email.description')}
          </p>
        </div>

        <div className="divide-y divide-border">
          <NotificationToggle
            label={t('notifications.email.triggerAlerts')}
            description={t('notifications.email.triggerAlertsDesc')}
            enabled={settings.triggerAlerts}
            onChange={updateSetting('triggerAlerts')}
            disabled
          />
          <NotificationToggle
            label={t('notifications.email.weeklyDigest')}
            description={t('notifications.email.weeklyDigestDesc')}
            enabled={settings.weeklyDigest}
            onChange={updateSetting('weeklyDigest')}
            disabled
          />
          <NotificationToggle
            label={t('notifications.email.securityAlerts')}
            description={t('notifications.email.securityAlertsDesc')}
            enabled={settings.securityAlerts}
            onChange={updateSetting('securityAlerts')}
            disabled
          />
          <NotificationToggle
            label={t('notifications.email.productUpdates')}
            description={t('notifications.email.productUpdatesDesc')}
            enabled={settings.productUpdates}
            onChange={updateSetting('productUpdates')}
            disabled
          />
        </div>

        <p className="text-text-muted text-xs mt-4">
          {t('notifications.email.comingSoon')}
        </p>
      </SettingsSection>

      {/* In-App Notifications */}
      <SettingsSection title={t('notifications.inApp.title')}>
        <div className="flex w-full flex-col gap-1">
          <p className="text-text-primary text-lg font-bold">{t('notifications.inApp.subtitle')}</p>
          <p className="text-text-secondary text-sm">
            {t('notifications.inApp.description')}
          </p>
        </div>
        <div className="mt-4 text-text-muted text-sm">
          <p>{t('notifications.inApp.comingSoon')}</p>
        </div>
      </SettingsSection>
    </div>
  );
};
