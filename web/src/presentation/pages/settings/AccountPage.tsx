import { LogOut } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { SettingsSection } from '@/presentation/components/features/settings';
import { Button } from '@/presentation/components/ui/Button';
import { useLogout, useUpdateDisplayName } from '@/presentation/hooks/useAuth';
import { useUpdateUsername } from '@/presentation/hooks/useOidc';
import { usePlansEnabled } from '@/presentation/hooks/usePlansEnabled';
import { useAuthStore } from '@/presentation/stores/authStore';

// Mirrors the API limit (domain.MaxDisplayNameLength); the server stays the judge.
const DISPLAY_NAME_MAX_LENGTH = 20;

// Mirrors the API rule (domain.NormalizeUsername): 3 to 32 characters from
// [a-z0-9._-], starting and ending with a letter or a digit. The server stays the judge.
const USERNAME_PATTERN = /^[a-z0-9][a-z0-9._-]{1,30}[a-z0-9]$/;

type UsernameError = 'invalid' | 'reserved' | 'taken' | 'rateLimited' | 'failed';

export const AccountPage: React.FC = () => {
  const { t } = useTranslation('settings');
  const navigate = useNavigate();
  const logout = useLogout();
  const { plansEnabled } = usePlansEnabled();
  const [isLoggingOut, setIsLoggingOut] = useState(false);
  const account = useAuthStore((state) => state.account);
  const updateDisplayName = useUpdateDisplayName();
  const savedName = account?.displayName ?? '';
  const [displayName, setDisplayName] = useState(savedName);
  const [nameInvalid, setNameInvalid] = useState(false);
  const updateUsername = useUpdateUsername();
  const savedUsername = account?.username ?? '';
  const [username, setUsername] = useState(savedUsername);
  const [usernameError, setUsernameError] = useState<UsernameError | null>(null);
  const normalizedUsername = username.trim().toLowerCase();
  const usernameFormatInvalid = normalizedUsername !== '' && !USERNAME_PATTERN.test(normalizedUsername);

  useEffect(() => {
    setDisplayName(savedName);
  }, [savedName]);

  useEffect(() => {
    setUsername(savedUsername);
  }, [savedUsername]);

  const saveUsername = async () => {
    setUsernameError(null);
    try {
      await updateUsername.mutateAsync(normalizedUsername);
      toast.success(t('account.username.saved'));
    } catch (error) {
      const { status, data } = error as { status?: number; data?: { error?: unknown } };
      setUsernameError(
        status === 409
          ? 'taken'
          : status === 400
            ? data?.error === 'username_reserved'
              ? 'reserved'
              : 'invalid'
            : status === 429
              ? 'rateLimited'
              : 'failed',
      );
    }
  };

  const saveDisplayName = async (next: string) => {
    setNameInvalid(false);
    try {
      await updateDisplayName.mutateAsync(next);
      toast.success(next.trim() === '' ? t('account.displayName.cleared') : t('account.displayName.saved'));
    } catch (error) {
      if ((error as { status?: number }).status === 400) {
        setNameInvalid(true);
        return;
      }
      toast.error(t('account.displayName.error'));
    }
  };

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
          {(account?.username || account?.email) && (
            <div className="flex flex-wrap items-center gap-4 text-sm">
              {account.username && (
                <div className="flex items-center gap-1.5">
                  <span className="text-text-secondary">{t('account.identity.usernameLabel')}</span>
                  <span className="font-mono text-xs text-text-primary">{account.username}</span>
                </div>
              )}
              {account.email && (
                <div className="flex items-center gap-1.5">
                  <span className="text-text-secondary">{t('account.identity.emailLabel')}</span>
                  <span className="font-mono text-xs text-text-primary">{account.email}</span>
                </div>
              )}
            </div>
          )}
          <div className="flex flex-wrap items-center gap-2.5">
            <span className="rounded-md border border-border bg-background px-2.5 py-1.5 font-mono text-xs text-text-primary">
              {account?.id || t('account.identity.notAvailable')}
            </span>
            {plansEnabled && account?.plan && (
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
        <form
          className="flex flex-col gap-2.5 border-b border-border pb-4"
          onSubmit={(event) => {
            event.preventDefault();
            void saveUsername();
          }}
        >
          <div>
            <p className="text-sm font-semibold text-text-primary">{t('account.username.title')}</p>
            <p className="text-text-secondary">{t('account.username.description')}</p>
          </div>
          <label className="flex flex-col gap-1.5">
            <span className="text-sm font-medium text-text-primary">{t('account.username.label')}</span>
            <input
              value={username}
              onChange={(event) => {
                setUsername(event.target.value);
                setUsernameError(null);
              }}
              maxLength={32}
              autoComplete="username"
              aria-invalid={usernameFormatInvalid || usernameError !== null}
              className="w-full max-w-sm rounded-md border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
            />
          </label>
          <span className={`text-xs ${usernameFormatInvalid ? 'text-error' : 'text-text-muted'}`}>
            {t('account.username.hint')}
          </span>
          {usernameError && (
            <p role="alert" className="text-sm text-error">
              {t(`account.username.errors.${usernameError}`)}
            </p>
          )}
          <div>
            <Button
              type="submit"
              variant="primary"
              isLoading={updateUsername.isPending}
              disabled={normalizedUsername === savedUsername || normalizedUsername === '' || usernameFormatInvalid}
            >
              {t('account.username.save')}
            </Button>
          </div>
        </form>

        <form
          className="flex flex-col gap-2.5"
          onSubmit={(event) => {
            event.preventDefault();
            void saveDisplayName(displayName);
          }}
        >
          <div>
            <p className="text-sm font-semibold text-text-primary">{t('account.displayName.title')}</p>
            <p className="text-text-secondary">
              {t('account.displayName.description', { max: DISPLAY_NAME_MAX_LENGTH })}
            </p>
          </div>
          <label className="flex flex-col gap-1.5">
            <span className="text-sm font-medium text-text-primary">{t('account.displayName.label')}</span>
            <input
              value={displayName}
              onChange={(event) => {
                setDisplayName(event.target.value);
                setNameInvalid(false);
              }}
              maxLength={DISPLAY_NAME_MAX_LENGTH}
              autoComplete="off"
              aria-invalid={nameInvalid}
              placeholder={t('account.displayName.placeholder')}
              className="w-full max-w-sm rounded-md border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
            />
          </label>
          {nameInvalid && (
            <p role="alert" className="text-sm text-error">
              {t('account.displayName.invalid', { max: DISPLAY_NAME_MAX_LENGTH })}
            </p>
          )}
          <div className="flex flex-wrap items-center gap-2.5">
            <Button
              type="submit"
              variant="primary"
              isLoading={updateDisplayName.isPending}
              disabled={displayName.trim() === savedName}
            >
              {t('account.displayName.save')}
            </Button>
            {savedName !== '' && (
              <Button
                type="button"
                variant="outline"
                disabled={updateDisplayName.isPending}
                onClick={() => void saveDisplayName('')}
              >
                {t('account.displayName.clear')}
              </Button>
            )}
          </div>
        </form>
      </SettingsSection>
    </div>
  );
};
