import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { Button } from '@/presentation/components/ui/Button';
import { ConfirmDialog } from '@/presentation/components/ui/ConfirmDialog';
import { useDeleteAccount } from '@/presentation/hooks/useAuth';

export const DangerZonePage: React.FC = () => {
  const { t } = useTranslation('settings');
  const navigate = useNavigate();
  const deleteAccount = useDeleteAccount();
  const [open, setOpen] = useState(false);
  const [osp, setOsp] = useState('');
  const [error, setError] = useState<'invalid_osp' | 'shared_tenant' | 'failed' | null>(null);

  const handleOpenChange = (next: boolean) => {
    setOpen(next);
    if (!next) {
      setOsp('');
      setError(null);
    }
  };

  const handleConfirm = async () => {
    setError(null);
    const result = await deleteAccount.mutateAsync(osp.trim());
    if (result.success) {
      toast.success(t('dangerZone.deleteAccount.inProgress'));
      navigate('/auth/login');
      return;
    }
    setError(result.error ?? 'failed');
  };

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
        consequence={t('dangerZone.deleteAccount.dialogConsequence')}
        confirmLabel={t('dangerZone.deleteAccount.confirm')}
        onConfirm={() => void handleConfirm()}
        isLoading={deleteAccount.isPending}
        confirmDisabled={osp.trim() === ''}
      >
        <label className="mt-4 flex flex-col gap-1.5">
          <span className="text-sm font-medium text-text-primary">{t('dangerZone.deleteAccount.ospLabel')}</span>
          <input
            type="password"
            autoComplete="off"
            value={osp}
            onChange={(event) => {
              setOsp(event.target.value);
              if (error === 'invalid_osp') setError(null);
            }}
            aria-invalid={error === 'invalid_osp'}
            className="rounded-md border border-border bg-background px-3 py-2 font-mono text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
          />
        </label>
        {error === 'invalid_osp' && (
          <p role="alert" className="mt-2 text-sm text-error">{t('dangerZone.deleteAccount.invalidOsp')}</p>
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
