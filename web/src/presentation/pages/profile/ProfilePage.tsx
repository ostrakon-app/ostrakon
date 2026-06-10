import { KeyRound, Trash2 } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { IntegrationGuide } from '../../components/features/IntegrationGuide';
import { Button } from '../../components/ui/Button';
import { useApiKeys, useDeleteApiKey } from '../../hooks/useApiKeys';
import { useLogout } from '../../hooks/useAuth';
import { useConfirm } from '../../hooks/useConfirm';
import { useAuthStore } from '../../stores/authStore';

export const ProfilePage: React.FC = () => {
  const navigate = useNavigate();
  const { t } = useTranslation('settings');
  const logout = useLogout();
  const { confirm } = useConfirm();
  const { format: formatDate } = useDateFormatter();
  const [isLoggingOut, setIsLoggingOut] = useState(false);
  const account = useAuthStore((state) => state.account);
  const { data: apiKeys = [], isLoading: isLoadingKeys } = useApiKeys();
  const { mutate: deleteApiKey, isPending: isDeletingKey } = useDeleteApiKey();

  const handleLogout = async () => {
    setIsLoggingOut(true);
    await logout();
    setIsLoggingOut(false);
  };

  const handleDeleteKey = async (keyId: string) => {
    const confirmed = await confirm({
      title: t('apiKeys.confirmDelete.title'),
      message: t('apiKeys.confirmDelete.message'),
      confirmText: t('actions.delete', { ns: 'common' }),
      cancelText: t('actions.cancel', { ns: 'common' }),
      variant: 'danger',
    });

    if (confirmed) {
      deleteApiKey(keyId);
    }
  };

  return (
    <div className="flex flex-col gap-8 p-4 max-w-4xl mx-auto w-full">
        {/* User Settings */}
        <section>
          <h2 className="text-sm font-medium uppercase tracking-wider text-text-secondary mb-3 px-1">{t('account.title')}</h2>
          <div className="flex flex-col rounded-xl bg-surface border border-border p-4">
            <div className="flex w-full flex-col gap-1">
              <p className="text-text-primary text-lg font-bold">{t('account.identity.title')}</p>
              <p className="text-text-secondary text-sm">{t('account.description')}</p>
            </div>
            <div className="flex flex-col sm:flex-row sm:items-center gap-3 justify-between mt-4">
              <div className="flex flex-col gap-1">
                <p className="text-text-secondary text-sm font-mono bg-surface-hover p-2 rounded w-fit">
                  {t('account.identity.idLabel')} {account?.id || t('account.identity.notAvailable')}
                </p>
                {account?.plan && (
                  <p className="text-text-muted text-xs">{t('account.identity.planLabel', { plan: account.plan })}</p>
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
          </div>
        </section>

        {/* API Keys */}
        <section>
          <h2 className="text-sm font-medium uppercase tracking-wider text-text-secondary mb-3 px-1">{t('apiKeys.management.title')}</h2>
          <div className="flex flex-col rounded-xl bg-surface border border-border overflow-hidden">
            <div className="p-4 border-b border-border">
              <p className="text-text-primary text-lg font-bold">{t('apiKeys.title')}</p>
              <p className="text-text-secondary text-sm mt-1">{t('apiKeys.description')}</p>
            </div>

            <div className="flex flex-col">
              {isLoadingKeys && (
                <p className="text-text-secondary text-sm text-center py-6">{t('apiKeys.loading')}</p>
              )}

              {!isLoadingKeys && apiKeys.length === 0 && (
                <p className="text-text-secondary text-sm text-center py-6">{t('apiKeys.empty')}</p>
              )}

              {!isLoadingKeys && apiKeys.map(key => (
                <div key={key.id} className="flex items-center gap-4 px-4 py-3 justify-between border-b border-border last:border-0">
                  <div className="flex items-center gap-4 overflow-hidden">
                    <div className="text-text-primary flex items-center justify-center rounded-lg bg-surface-hover shrink-0 size-10">
                      <KeyRound className="w-6 h-6" />
                    </div>
                    <div className="flex flex-col justify-center overflow-hidden">
                      <p className="text-text-primary text-sm font-medium truncate">{key.name}</p>
                      <div className="flex flex-wrap gap-1 mt-0.5">
                        {key.scopes.map(scope => (
                          <span key={scope} className="text-text-muted text-xs bg-surface px-1.5 py-0.5 rounded">
                            {scope}
                          </span>
                        ))}
                      </div>
                    </div>
                  </div>
                  <div className="flex items-center gap-3 shrink-0">
                    {key.lastUsedAt && (
                      <p className="text-text-muted text-xs">
                        {t('apiKeys.lastUsed')} {formatDate(key.lastUsedAt)}
                      </p>
                    )}
                    <button
                      onClick={() => handleDeleteKey(key.id)}
                      disabled={isDeletingKey}
                      className="text-error hover:text-error/80 p-2 rounded-full hover:bg-surface-hover disabled:opacity-50"
                    >
                      <Trash2 className="w-6 h-6" />
                    </button>
                  </div>
                </div>
              ))}
            </div>

            <div className="p-4 border-t border-border bg-surface">
              <Button onClick={() => navigate('/create-key')} fullWidth variant="primary" className="h-10 text-sm">
                {t('apiKeys.createNew')}
              </Button>
            </div>
          </div>
        </section>

        {/* API Playground */}
        <section>
          <IntegrationGuide triggerId="YOUR_TRIGGER_ID" />
        </section>

        {/* Danger Zone */}
        <section>
          <h2 className="text-sm font-medium uppercase tracking-wider text-error mb-3 px-1">{t('dangerZone.title')}</h2>
          <div className="flex flex-col rounded-xl border border-error/30 bg-error/5 p-4">
            <p className="text-text-primary text-lg font-bold">{t('dangerZone.deleteAccount.title')}</p>
            <p className="text-error/80 text-sm mt-1 mb-4">{t('dangerZone.deleteAccount.description')}</p>
            <Button variant="danger">{t('dangerZone.deleteAccount.deleteButton')}</Button>
          </div>
        </section>
    </div>
  );
};
