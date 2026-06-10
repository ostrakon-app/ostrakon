import { Copy, RefreshCw } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { SettingsSection } from '@/presentation/components/features/settings';
import { Button } from '@/presentation/components/ui/Button';
import { useRotateOsp } from '@/presentation/hooks/useAuth';
import { useConfirm } from '@/presentation/hooks/useConfirm';

export const SecurityPage: React.FC = () => {
  const { t } = useTranslation(['settings', 'common']);
  const { mutate: rotateOsp, isPending: isRotating } = useRotateOsp();
  const { confirm } = useConfirm();
  const [newOsp, setNewOsp] = useState<string | null>(null);

  const handleRotateOsp = async () => {
    const confirmed = await confirm({
      title: t('settings:security.confirmRegenerate.title'),
      message: t('settings:security.confirmRegenerate.message'),
      confirmText: t('settings:security.confirmRegenerate.confirm'),
      cancelText: t('common:actions.cancel'),
      variant: 'danger',
    });

    if (confirmed) {
      rotateOsp(undefined, {
        onSuccess: (data) => {
          setNewOsp(data.osp ?? null);
        },
      });
    }
  };

  const copyToClipboard = async (text: string) => {
    await navigator.clipboard.writeText(text);
  };

  return (
    <div className="flex flex-col gap-8">
      <div>
        <h1 className="text-2xl font-bold text-text-primary">{t('settings:security.title')}</h1>
        <p className="text-text-secondary mt-1">
          {t('settings:security.description')}
        </p>
      </div>

      {/* OSP Rotation */}
      <SettingsSection title={t('settings:security.auth.title')}>
        <div className="flex w-full flex-col gap-1">
          <p className="text-text-primary text-lg font-bold">{t('settings:security.auth.ospTitle')}</p>
          <p className="text-text-secondary text-sm">
            {t('settings:security.auth.ospDescription')}
          </p>
        </div>

        {newOsp && (
          <div className="mt-4 p-4 bg-success/10 border border-success/30 rounded-lg">
            <p className="text-success text-sm font-medium mb-2">
              {t('settings:security.auth.newPasswordGenerated')}
            </p>
            <div className="flex items-center gap-2">
              <code className="flex-1 bg-surface-hover px-3 py-2 rounded text-sm font-mono text-text-primary">
                {newOsp}
              </code>
              <Button
                variant="secondary"
                className="shrink-0"
                onClick={() => copyToClipboard(newOsp)}
                icon={<Copy className="w-5 h-5" />}
              />
            </div>
            <p className="text-warning text-xs mt-2">
              {t('settings:security.auth.savePasswordWarning')}
            </p>
          </div>
        )}

        <div className="mt-4">
          <Button
            variant="secondary"
            onClick={handleRotateOsp}
            isLoading={isRotating}
            icon={<RefreshCw className="w-5 h-5 mr-2" />}
          >
            {t('settings:security.auth.regeneratePassword')}
          </Button>
        </div>
      </SettingsSection>

      {/* Active Sessions */}
      <SettingsSection title={t('settings:security.sessions.title')}>
        <div className="flex w-full flex-col gap-1">
          <p className="text-text-primary text-lg font-bold">{t('settings:security.sessions.subtitle')}</p>
          <p className="text-text-secondary text-sm">
            {t('settings:security.sessions.description')}
          </p>
        </div>
        <div className="mt-4 text-text-muted text-sm">
          <p>{t('settings:security.sessions.comingSoon')}</p>
        </div>
      </SettingsSection>

      {/* Login History */}
      <SettingsSection title={t('settings:security.loginHistory.title')}>
        <div className="flex w-full flex-col gap-1">
          <p className="text-text-primary text-lg font-bold">{t('settings:security.loginHistory.subtitle')}</p>
          <p className="text-text-secondary text-sm">
            {t('settings:security.loginHistory.description')}
          </p>
        </div>
        <div className="mt-4 text-text-muted text-sm">
          <p>{t('settings:security.loginHistory.comingSoon')}</p>
        </div>
      </SettingsSection>
    </div>
  );
};
