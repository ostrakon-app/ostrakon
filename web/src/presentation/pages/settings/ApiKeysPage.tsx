import { Plus, Trash2 } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { APIKey } from '@/domain/entities/ApiKey';
import { CreateKeyModal } from '@/presentation/components/features/settings';
import { Button } from '@/presentation/components/ui/Button';
import { ConfirmDialog } from '@/presentation/components/ui/ConfirmDialog';
import { useApiKeys, useDeleteApiKey } from '@/presentation/hooks/useApiKeys';
import { useDateFormatter } from '@/shared/utils/dateFormatter';

export const ApiKeysPage: React.FC = () => {
  const { t } = useTranslation(['settings', 'common']);
  const { format: formatDate } = useDateFormatter();
  const { data: apiKeys = [], isLoading } = useApiKeys();
  const { mutate: deleteApiKey, isPending: isDeleting } = useDeleteApiKey();

  const [modalOpen, setModalOpen] = useState(false);
  const [revoking, setRevoking] = useState<APIKey | null>(null);

  const handleRevoke = () => {
    if (!revoking) return;
    deleteApiKey(revoking.id, {
      onSuccess: () => setRevoking(null),
      onError: () => toast.error(t('settings:apiKeys.revokeError')),
    });
  };

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-wrap items-center gap-3">
        <div className="min-w-48 flex-1">
          <h1 className="text-2xl font-bold text-text-primary">{t('settings:apiKeys.title')}</h1>
          <p className="mt-1 text-text-secondary">{t('settings:apiKeys.description')}</p>
        </div>
        <Button variant="primary" icon={<Plus className="size-4" />} onClick={() => setModalOpen(true)}>
          {t('settings:apiKeys.newKey')}
        </Button>
      </div>

      <div className="overflow-x-auto rounded-lg border border-border bg-surface">
        <div className="min-w-[760px]">
          <div className="grid grid-cols-[150px_minmax(220px,1fr)_110px_90px_64px] gap-3 border-b border-border px-4 py-2.5 text-xs font-medium uppercase tracking-widest text-text-muted">
            <div>{t('settings:apiKeys.columns.name')}</div>
            <div>{t('settings:apiKeys.columns.scopes')}</div>
            <div>{t('settings:apiKeys.columns.lastUsed')}</div>
            <div>{t('settings:apiKeys.columns.created')}</div>
            <div />
          </div>

          {isLoading && (
            <div className="px-4 py-6 text-center text-sm text-text-secondary">
              {t('settings:apiKeys.loading')}
            </div>
          )}

          {!isLoading && apiKeys.length === 0 && (
            <div className="px-4 py-8 text-center text-sm text-text-secondary">
              {t('settings:apiKeys.empty')}
            </div>
          )}

          {!isLoading &&
            apiKeys.map((key) => (
              <div
                key={key.id}
                className="grid grid-cols-[150px_minmax(220px,1fr)_110px_90px_64px] items-center gap-3 border-t border-border px-4 py-2.5"
              >
                <div className="truncate text-sm font-medium text-text-primary">{key.name}</div>
                <div className="flex flex-wrap gap-1">
                  {key.scopes.map((scope) => (
                    <span
                      key={scope}
                      className="rounded border border-border bg-background px-1.5 py-0.5 font-mono text-xs text-text-secondary"
                    >
                      {scope}
                    </span>
                  ))}
                </div>
                <div className="text-sm text-text-secondary">
                  {key.lastUsedAt ? formatDate(key.lastUsedAt) : '—'}
                </div>
                <div className="text-sm text-text-secondary">{formatDate(key.createdAt)}</div>
                <div className="flex justify-end">
                  <button
                    type="button"
                    onClick={() => setRevoking(key)}
                    title={t('settings:apiKeys.revoke')}
                    aria-label={t('settings:apiKeys.revoke')}
                    className="grid size-7 place-items-center rounded-md border border-border text-text-secondary transition-colors hover:border-error hover:text-error"
                  >
                    <Trash2 className="size-4" />
                  </button>
                </div>
              </div>
            ))}
        </div>
      </div>

      <CreateKeyModal open={modalOpen} onOpenChange={setModalOpen} />

      <ConfirmDialog
        open={!!revoking}
        onOpenChange={(next) => !next && setRevoking(null)}
        title={t('settings:apiKeys.confirmRevoke.title')}
        consequence={t('settings:apiKeys.confirmRevoke.message')}
        confirmLabel={t('settings:apiKeys.revoke')}
        cancelLabel={t('common:actions.cancel')}
        onConfirm={handleRevoke}
        isLoading={isDeleting}
      />
    </div>
  );
};
