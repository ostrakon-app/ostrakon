import { LogOut } from 'lucide-react';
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
    <div className="flex flex-col gap-4">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-text-primary">{t('account.title')}</h1>
        <p className="mt-0.5 text-text-secondary">{t('account.description')}</p>
      </div>

      <SettingsSection title={t('account.identity.title')}>
        <div className="flex flex-col gap-2.5">
          <div>
            <p className="text-sm font-semibold text-text-primary">{t('account.identity.subtitle')}</p>
            <p className="text-text-secondary">{t('account.identity.description')}</p>
          </div>
          <div className="flex flex-wrap items-center gap-2.5">
            <span className="rounded-md border border-border bg-background px-2.5 py-1.5 font-mono text-xs text-text-primary">
              {account?.id || t('account.identity.notAvailable')}
            </span>
            {account?.plan && (
              <button
                type="button"
                onClick={() => navigate('/settings/plan')}
                className="cursor-pointer text-xs text-text-secondary hover:text-text-primary"
              >
                {t('account.identity.planLabel', { plan: account.plan })} · {t('account.identity.viewPlanDetails')}
              </button>
            )}
            <div className="flex-1" />
            <Button variant="outline" onClick={handleLogout} isLoading={isLoggingOut} icon={<LogOut className="size-4" />}>
              {t('account.logout')}
            </Button>
          </div>
        </div>
      </SettingsSection>

      <SettingsSection title={t('account.personalInfo.title')}>
        <div className="flex flex-col gap-2.5">
          <div>
            <p className="text-sm font-semibold text-text-primary">{t('account.personalInfo.subtitle')}</p>
            <p className="text-text-secondary">{t('account.personalInfo.description')}</p>
          </div>
          <p className="text-xs text-text-muted">{t('account.personalInfo.comingSoon')}</p>
        </div>
      </SettingsSection>
    </div>
  );
};
