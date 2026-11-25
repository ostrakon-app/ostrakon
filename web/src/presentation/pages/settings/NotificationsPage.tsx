import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { SettingsSection } from '@/presentation/components/features/settings';
import { Toggle } from '@/presentation/components/ui/Toggle';
import { migrateLegacyStorageKey } from '@/shared/utils/migrateStorageKey';

interface NotificationRowProps {
  label: string;
  description: string;
  enabled: boolean;
  onChange: (enabled: boolean) => void;
}

const STORAGE_KEY = 'os-notification-preferences';
migrateLegacyStorageKey('bc-notification-preferences', STORAGE_KEY);

type NotificationSettings = {
  triggerAlerts: boolean;
  weeklyDigest: boolean;
  securityAlerts: boolean;
  productUpdates: boolean;
};

const DEFAULT_SETTINGS: NotificationSettings = {
  triggerAlerts: true,
  weeklyDigest: false,
  securityAlerts: true,
  productUpdates: false,
};

const loadSettings = (): NotificationSettings => {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return DEFAULT_SETTINGS;
    return { ...DEFAULT_SETTINGS, ...(JSON.parse(raw) as Partial<NotificationSettings>) };
  } catch {
    // Corrupted or unavailable storage — fall back to defaults.
    return DEFAULT_SETTINGS;
  }
};

const NotificationRow: React.FC<NotificationRowProps> = ({ label, description, enabled, onChange }) => {
  return (
    <div className="flex items-center gap-3 border-b border-border py-2.5">
      <div className="flex-1">
        <p className="text-sm font-medium text-text-primary">{label}</p>
        <p className="text-xs text-text-secondary">{description}</p>
      </div>
      <Toggle checked={enabled} onChange={onChange} />
    </div>
  );
};

export const NotificationsPage: React.FC = () => {
  const { t } = useTranslation('settings');
  const [settings, setSettings] = useState<NotificationSettings>(loadSettings);

  const updateSetting = (key: keyof NotificationSettings) => (value: boolean) => {
    setSettings((prev) => {
      const next = { ...prev, [key]: value };
      try {
        localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
      } catch {
        // Storage unavailable — keep the in-memory value.
      }
      return next;
    });
  };

  return (
    <div className="flex flex-col gap-4">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-text-primary">{t('notifications.title')}</h1>
        <p className="mt-0.5 text-text-secondary">{t('notifications.description')}</p>
      </div>

      <SettingsSection title={t('notifications.email.title')}>
        <div className="flex flex-col">
          <NotificationRow
            label={t('notifications.email.triggerAlerts')}
            description={t('notifications.email.triggerAlertsDesc')}
            enabled={settings.triggerAlerts}
            onChange={updateSetting('triggerAlerts')}
          />
          <NotificationRow
            label={t('notifications.email.weeklyDigest')}
            description={t('notifications.email.weeklyDigestDesc')}
            enabled={settings.weeklyDigest}
            onChange={updateSetting('weeklyDigest')}
          />
          <NotificationRow
            label={t('notifications.email.securityAlerts')}
            description={t('notifications.email.securityAlertsDesc')}
            enabled={settings.securityAlerts}
            onChange={updateSetting('securityAlerts')}
          />
          <NotificationRow
            label={t('notifications.email.productUpdates')}
            description={t('notifications.email.productUpdatesDesc')}
            enabled={settings.productUpdates}
            onChange={updateSetting('productUpdates')}
          />
          <p className="pt-2.5 text-xs text-text-secondary">{t('notifications.email.note')}</p>
        </div>
      </SettingsSection>

      <SettingsSection title={t('notifications.inApp.title')}>
        <div className="flex flex-col gap-2.5">
          <div>
            <p className="text-sm font-semibold text-text-primary">{t('notifications.inApp.subtitle')}</p>
            <p className="text-text-secondary">{t('notifications.inApp.description')}</p>
          </div>
          <p className="text-xs text-text-secondary">{t('notifications.inApp.comingSoon')}</p>
        </div>
      </SettingsSection>
    </div>
  );
};
