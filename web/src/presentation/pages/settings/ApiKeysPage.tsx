import { Plus, Trash2, X } from 'lucide-react';
import React, { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { CreateKeyModal } from '@/presentation/components/features/settings';
import { Button } from '@/presentation/components/ui/Button';
import { useApiKeys, useDeleteApiKey } from '@/presentation/hooks/useApiKeys';
import { useDateFormatter } from '@/shared/utils/dateFormatter';

// The tracks sum to 838px with gaps and padding, so 840 keeps the table inside
// the 860px content column instead of showing a 2px scrollbar.
const GRID_COLUMNS = 'grid-cols-[150px_130px_minmax(220px,1fr)_90px_80px_76px]';
const CONFIRM_TIMEOUT_MS = 5000;

export const ApiKeysPage: React.FC = () => {
  const { t } = useTranslation(['settings', 'common']);
  const { format: formatDate } = useDateFormatter();
  const { data: apiKeys = [], isLoading } = useApiKeys();
  const { mutate: deleteApiKey, isPending: isDeleting } = useDeleteApiKey();

  const [modalOpen, setModalOpen] = useState(false);
  const [confirmingId, setConfirmingId] = useState<string | null>(null);
  const confirmRef = useRef<HTMLButtonElement>(null);

  // The trash button unmounts when the row enters its confirm state, so move
  // focus to the destructive button and disarm it if the user walks away.
  useEffect(() => {
    if (!confirmingId) return;
    confirmRef.current?.focus();
    const timer = window.setTimeout(() => setConfirmingId(null), CONFIRM_TIMEOUT_MS);
    return () => window.clearTimeout(timer);
  }, [confirmingId]);

  const handleRevoke = (id: string) => {
    deleteApiKey(id, {
      onSuccess: () => setConfirmingId(null),
      onError: () => toast.error(t('settings:apiKeys.revokeError')),
    });
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <div className="min-w-48 flex-1">
          <h1 className="text-2xl font-bold tracking-tight text-text-primary">{t('settings:apiKeys.title')}</h1>
          <p className="mt-0.5 text-text-secondary">{t('settings:apiKeys.description')}</p>
        </div>
        <Button variant="primary" icon={<Plus className="size-4" />} onClick={() => setModalOpen(true)}>
          {t('settings:apiKeys.newKey')}
        </Button>
      </div>

      <div className="overflow-x-auto rounded-lg border border-border bg-surface">
        <div className="min-w-[840px]">
          <div className={`grid ${GRID_COLUMNS} gap-3 border-b border-border px-4 py-2.5 text-xs font-medium uppercase tracking-widest text-text-secondary`}>
            <div>{t('settings:apiKeys.columns.name')}</div>
            <div>{t('settings:apiKeys.columns.key')}</div>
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
                className={`grid ${GRID_COLUMNS} items-center gap-3 border-t border-border px-4 py-2.5`}
              >
                <div className="truncate text-sm font-medium text-text-primary">{key.name}</div>
                <div className="truncate font-mono text-xs text-text-secondary">{key.id}</div>
                <div className="flex flex-wrap gap-1">
                  {key.scopes.map((scope) => (
                    <span
                      key={scope}
                      className="rounded border border-border bg-surface-elevated px-1.5 py-0.5 font-mono text-xs text-text-secondary"
                    >
                      {scope}
                    </span>
                  ))}
                </div>
                <div className="text-sm text-text-secondary">
                  {key.lastUsedAt ? formatDate(key.lastUsedAt) : '—'}
                </div>
                <div className="text-sm text-text-secondary">{formatDate(key.createdAt)}</div>
                <div className="flex items-center justify-end gap-1.5" aria-live="polite">
                  {confirmingId === key.id ? (
                    <>
                      <button
                        ref={confirmRef}
                        type="button"
                        onClick={() => handleRevoke(key.id)}
                        disabled={isDeleting}
                        className="rounded-sm bg-error/20 px-2 py-1 text-xs font-semibold text-error transition-colors hover:bg-error/30 disabled:opacity-50"
                      >
                        {t('settings:apiKeys.revoke')}
                      </button>
                      <button
                        type="button"
                        onClick={() => setConfirmingId(null)}
                        aria-label={t('common:actions.cancel')}
                        className="text-text-secondary transition-colors hover:text-text-primary"
                      >
                        <X className="size-4" />
                      </button>
                    </>
                  ) : (
                    <button
                      type="button"
                      onClick={() => setConfirmingId(key.id)}
                      title={t('settings:apiKeys.revoke')}
                      aria-label={t('settings:apiKeys.revoke')}
                      className="grid size-7 place-items-center rounded-md border border-border text-text-secondary transition-colors hover:border-error hover:text-error"
                    >
                      <Trash2 className="size-4" />
                    </button>
                  )}
                </div>
              </div>
            ))}
        </div>
      </div>

      <CreateKeyModal open={modalOpen} onOpenChange={setModalOpen} />
    </div>
  );
};
