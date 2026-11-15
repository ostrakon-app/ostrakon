import { Copy, RefreshCw } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { SettingsSection } from '@/presentation/components/features/settings';
import { Button } from '@/presentation/components/ui/Button';
import { ConfirmDialog } from '@/presentation/components/ui/ConfirmDialog';
import { useRotateOsp } from '@/presentation/hooks/useAuth';

export const SecurityPage: React.FC = () => {
  const { t } = useTranslation(['settings', 'common']);
  const { mutate: rotateOsp, isPending: isRotating } = useRotateOsp();
  const [newOsp, setNewOsp] = useState<string | null>(null);
  const [confirmOpen, setConfirmOpen] = useState(false);

  const handleRotateOsp = () => {
    rotateOsp(undefined, {
      onSuccess: (data) => {
        if (!data.success) {
          toast.error(t('settings:security.auth.rotateError'));
          return;
        }
        setNewOsp(data.osp ?? null);
        setConfirmOpen(false);
      },
    });
  };

  const copyToClipboard = async (text: string) => {
    await navigator.clipboard.writeText(text);
  };

  return (
    <div className="flex flex-col gap-4">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-text-primary">{t('settings:security.title')}</h1>
        <p className="mt-0.5 text-text-secondary">{t('settings:security.description')}</p>
      </div>

      <SettingsSection title={t('settings:security.auth.title')}>
        <div className="flex flex-col gap-2.5">
          <div>
            <p className="text-sm font-semibold text-text-primary">{t('settings:security.auth.ospTitle')}</p>
            <p className="text-text-secondary">{t('settings:security.auth.ospDescription')}</p>
          </div>

          {newOsp && (
            <div className="flex flex-col gap-1.5 rounded-md border border-success p-3">
              <p className="font-medium text-success">{t('settings:security.auth.newPasswordGenerated')}</p>
              <div className="flex items-center gap-2">
                <code className="min-w-0 flex-1 rounded-md border border-border bg-background px-2.5 py-2 font-mono text-xs text-text-primary break-all">
                  {newOsp}
                </code>
                <Button
                  variant="outline"
                  size="sm"
                  className="shrink-0"
                  onClick={() => copyToClipboard(newOsp)}
                  icon={<Copy className="size-4" />}
                >
                  {t('common:actions.copy')}
                </Button>
              </div>
              <p className="text-xs text-warning">{t('settings:security.auth.savePasswordWarning')}</p>
            </div>
          )}

          <Button
            variant="outline"
            className="self-start"
            onClick={() => setConfirmOpen(true)}
            isLoading={isRotating}
            icon={<RefreshCw className="size-4" />}
          >
            {t('settings:security.auth.regeneratePassword')}
          </Button>
        </div>
      </SettingsSection>

      <SettingsSection title={t('settings:security.sessions.title')}>
        <div className="flex flex-col gap-2.5">
          <div>
            <p className="text-sm font-semibold text-text-primary">{t('settings:security.sessions.subtitle')}</p>
            <p className="text-text-secondary">{t('settings:security.sessions.description')}</p>
          </div>
          <p className="text-xs text-text-muted">{t('settings:security.sessions.comingSoon')}</p>
        </div>
      </SettingsSection>

      <SettingsSection title={t('settings:security.loginHistory.title')}>
        <div className="flex flex-col gap-2.5">
          <div>
            <p className="text-sm font-semibold text-text-primary">{t('settings:security.loginHistory.subtitle')}</p>
            <p className="text-text-secondary">{t('settings:security.loginHistory.description')}</p>
          </div>
          <p className="text-xs text-text-muted">{t('settings:security.loginHistory.comingSoon')}</p>
        </div>
      </SettingsSection>

      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        title={t('settings:security.confirmRegenerate.title')}
        consequence={t('settings:security.confirmRegenerate.message')}
        confirmLabel={t('settings:security.confirmRegenerate.confirm')}
        cancelLabel={t('common:actions.cancel')}
        onConfirm={handleRotateOsp}
        isLoading={isRotating}
      />
    </div>
  );
};
