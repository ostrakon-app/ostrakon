import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router-dom';
import { Button } from '@/presentation/components/ui/Button';
import { ConfirmDialog } from '@/presentation/components/ui/ConfirmDialog';
import { useDeleteAccount } from '@/presentation/hooks/useAuth';
import { useAuthStore } from '@/presentation/stores/authStore';
import type { DeleteAccountError } from '@/shared/useCases/auth';
import { StepUpPrompt } from './StepUpPrompt';

export const DangerZonePage: React.FC = () => {
  const { t } = useTranslation('settings');
  const navigate = useNavigate();
  const account = useAuthStore((state) => state.account);
  const deleteAccount = useDeleteAccount();
  const [open, setOpen] = useState(false);
  const [confirmation, setConfirmation] = useState('');
  const [error, setError] = useState<DeleteAccountError | null>(null);

  const hasPassword = account?.hasPassword !== false;

  const handleOpenChange = (next: boolean) => {
    setOpen(next);
    if (!next) {
      setConfirmation('');
      setError(null);
    }
  };

  const handleConfirm = async () => {
    setError(null);
    const payload = hasPassword
      ? { password: confirmation }
      : { confirmUsername: confirmation };
    const result = await deleteAccount.mutateAsync(payload);
    if (result.success) {
      navigate('/auth/login?deleted=1');
      return;
    }
    setError(result.error ?? 'failed');
  };

  const confirmDisabled = hasPassword
    ? confirmation.length === 0
    : confirmation.trim().length === 0;

  return (
    <div className="flex flex-col gap-4">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-text-primary">{t('dangerZone.title')}</h1>
        <p className="mt-0.5 text-text-secondary">{t('dangerZone.description')}</p>
      </div>

      <div className="flex flex-col gap-2.5 rounded-lg border border-error bg-surface p-4">
        <p className="font-semibold text-text-primary">{t('dangerZone.deleteAccount.whatHappens')}</p>
        <ul className="flex flex-col gap-1 text-sm text-error">
          <li>{t('dangerZone.deleteAccount.triggersDeleted')}</li>
          <li>{t('dangerZone.deleteAccount.apiKeysRevoked')}</li>
          <li>{t('dangerZone.deleteAccount.eventsDeleted')}</li>
          <li>{t('dangerZone.deleteAccount.sharedAccessLost')}</li>
        </ul>
        <Button variant="destructive" className="self-start" onClick={() => setOpen(true)}>
          {t('dangerZone.deleteAccount.deleteButton')}
        </Button>
      </div>

      <ConfirmDialog
        open={open}
        onOpenChange={handleOpenChange}
        title={t('dangerZone.deleteAccount.dialogTitle')}
        consequence={
          hasPassword
            ? t('dangerZone.deleteAccount.dialogConsequence')
            : t('dangerZone.deleteAccount.dialogConsequenceUsername', {
                username: account?.username ?? '',
              })
        }
        confirmLabel={t('dangerZone.deleteAccount.confirm')}
        onConfirm={() => void handleConfirm()}
        isLoading={deleteAccount.isPending}
        confirmDisabled={confirmDisabled}
      >
        <label className="mt-4 flex flex-col gap-1.5">
          <span className="text-sm font-medium text-text-primary">
            {hasPassword
              ? t('dangerZone.deleteAccount.passwordLabel')
              : t('dangerZone.deleteAccount.usernameLabel')}
          </span>
          <input
            type={hasPassword ? 'password' : 'text'}
            autoComplete={hasPassword ? 'current-password' : 'off'}
            value={confirmation}
            onChange={(event) => {
              setConfirmation(event.target.value);
              if (error === 'invalid_credentials') setError(null);
            }}
            aria-invalid={error === 'invalid_credentials'}
            className="rounded-md border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
          />
        </label>
        {error === 'invalid_credentials' && (
          <p role="alert" className="mt-2 text-sm text-error">
            {hasPassword
              ? t('dangerZone.deleteAccount.invalidPassword')
              : t('dangerZone.deleteAccount.invalidUsername')}
          </p>
        )}
        {error === 'stepup_required' && (
          <div className="mt-2 flex flex-col gap-2">
            <StepUpPrompt />
          </div>
        )}
        {error === 'shared_tenant' && (
          <p role="alert" className="mt-2 text-sm text-error">
            {t('dangerZone.deleteAccount.sharedTenant')}{' '}
            <Link to="/orgs" className="underline">{t('dangerZone.deleteAccount.sharedTenantLink')}</Link>
          </p>
        )}
        {error === 'failed' && (
          <p role="alert" className="mt-2 text-sm text-error">{t('dangerZone.deleteAccount.failed')}</p>
        )}
      </ConfirmDialog>
    </div>
  );
};
