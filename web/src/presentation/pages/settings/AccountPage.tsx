import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { SettingsSection } from '@/presentation/components/features/settings';
import { Button } from '@/presentation/components/ui/Button';
import { useLogout } from '@/presentation/hooks/useAuth';
import { useAuthStore } from '@/presentation/stores/authStore';

export const AccountPage: React.FC = () => {
  const { t } = useTranslation('settings');
  const navigate = useNavigate();
  const logout = useLogout();
  const [isLoggingOut, setIsLoggingOut] = useState(false);
  const account = useAuthStore((state) => state.account);

  const handleLogout = async () => {
    setIsLoggingOut(true);
    await logout();
    setIsLoggingOut(false);
  };

  return (
    <div className="flex flex-col gap-8">
      <div>
        <h1 className="text-2xl font-bold text-text-primary">{t('account.title')}</h1>
        <p className="text-text-secondary mt-1">{t('account.description')}</p>
      </div>

      <SettingsSection title={t('account.identity.title')}>
        <div className="flex w-full flex-col gap-1">
          <p className="text-text-primary text-lg font-bold">{t('account.identity.subtitle')}</p>
          <p className="text-text-secondary text-sm">
            {t('account.identity.description')}
          </p>
        </div>
        <div className="flex flex-col sm:flex-row sm:items-center gap-3 justify-between mt-4">
          <div className="flex flex-col gap-1">
            <p className="text-text-secondary text-sm font-mono bg-surface-hover p-2 rounded w-fit">
              {t('account.identity.idLabel')} {account?.id || t('account.identity.notAvailable')}
            </p>
            {account?.plan && (
              <button
                onClick={() => navigate('/settings/plan')}
                className="text-primary text-xs hover:underline w-fit"
              >
                {t('account.identity.planLabel', { plan: account.plan })} - {t('account.identity.viewPlanDetails')}
              </button>
            )}
          </div>
          <Button
            variant="secondary"
            className="h-8 text-sm"
            onClick={handleLogout}
            isLoading={isLoggingOut}
          >
            {t('account.logout')}
          </Button>
        </div>
      </SettingsSection>

      <SettingsSection title={t('account.personalInfo.title')}>
        <div className="flex w-full flex-col gap-1">
          <p className="text-text-primary text-lg font-bold">{t('account.personalInfo.subtitle')}</p>
          <p className="text-text-secondary text-sm">
            {t('account.personalInfo.description')}
          </p>
        </div>
        <div className="mt-4 text-text-muted text-sm">
          <p>{t('account.personalInfo.comingSoon')}</p>
        </div>
      </SettingsSection>
    </div>
  );
};
