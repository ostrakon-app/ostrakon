import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { OidcReturn } from '@/infrastructure/api/authApi';
import { Button } from '@/presentation/components/ui/Button';
import { useOidcProviders, useOidcStepUp } from '@/presentation/hooks/useOidc';
import { useAuthStore } from '@/presentation/stores/authStore';
import { classifyOidcActionError } from '@/shared/auth/oidcCodes';

// Shown when the API answers 403 stepup_required to an account without a
// password: one button per linked provider that the instance still configures.
// returnTo is the page the API sends the browser back to once the step-up is done.
export const StepUpPrompt: React.FC<{ returnTo?: OidcReturn }> = ({ returnTo }) => {
  const { t } = useTranslation('settings');
  const account = useAuthStore((state) => state.account);
  const { data: providers = [] } = useOidcProviders();
  const stepUp = useOidcStepUp();
  const [failure, setFailure] = useState<'unavailable' | 'failed' | null>(null);

  const identities = account?.identities ?? [];
  const linked = providers.filter((p) => identities.some((i) => i.provider === p.id));

  const start = async (id: string) => {
    setFailure(null);
    try {
      window.location.assign(await stepUp.mutateAsync({ id, returnTo }));
    } catch (err) {
      setFailure(classifyOidcActionError(err) === 'unavailable' ? 'unavailable' : 'failed');
    }
  };

  return (
    <>
      <div role="alert" className="flex flex-col gap-2 rounded-md border border-border bg-surface-elevated p-3">
        <p className="text-sm text-text-primary">{t('security.connections.stepUpPrompt')}</p>
        {linked.length === 0 ? (
          <p className="text-sm text-error">{t('security.connections.stepUpUnavailable')}</p>
        ) : (
          <div className="flex flex-wrap gap-2">
            {linked.map((provider) => (
              <Button
                key={provider.id}
                variant="primary"
                size="sm"
                isLoading={stepUp.isPending}
                onClick={() => void start(provider.id)}
              >
                {t('security.connections.stepUpWith', { name: provider.name })}
              </Button>
            ))}
          </div>
        )}
      </div>
      {failure && (
        <p role="alert" className="text-sm text-error">
          {t(failure === 'unavailable' ? 'security.connections.unavailable' : 'security.connections.error')}
        </p>
      )}
    </>
  );
};
