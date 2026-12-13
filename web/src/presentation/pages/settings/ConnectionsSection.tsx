import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'react-router-dom';
import { toast } from 'sonner';
import type { OidcIdentity } from '@/domain/entities/Account';
import { SettingsSection } from '@/presentation/components/features/settings';
import { Button } from '@/presentation/components/ui/Button';
import { ConfirmDialog } from '@/presentation/components/ui/ConfirmDialog';
import {
  refreshAccount,
  useOidcLink,
  useOidcProviders,
  useOidcStepUp,
  useOidcUnlink,
} from '@/presentation/hooks/useOidc';
import { useAuthStore } from '@/presentation/stores/authStore';
import {
  SETTINGS_ERROR_CODES,
  classifyOidcActionError,
  toMessageKey,
  type OidcActionError,
} from '@/shared/auth/oidcCodes';

interface ConnectionRow {
  id: string;
  name: string;
  configured: boolean;
  identity?: OidcIdentity;
}

interface ConnectionsSectionProps {
  // Set by the page when an action needs a step-up and the account has no password.
  stepUpNeeded: boolean;
  onStepUpNeeded: () => void;
}

const ACTION_ERROR_KEYS: Record<Exclude<OidcActionError, 'stepup_required'>, string> = {
  invalid_credentials: 'security.connections.invalidPassword',
  last_login_method: 'security.connections.lastMethodError',
  unavailable: 'security.connections.unavailable',
  failed: 'security.connections.error',
};

export const ConnectionsSection: React.FC<ConnectionsSectionProps> = ({
  stepUpNeeded,
  onStepUpNeeded,
}) => {
  const { t } = useTranslation(['settings', 'common']);
  const account = useAuthStore((state) => state.account);
  const { data: providers = [], isSuccess: providersLoaded } = useOidcProviders();
  const link = useOidcLink();
  const unlink = useOidcUnlink();
  const stepUp = useOidcStepUp();

  const [searchParams, setSearchParams] = useSearchParams();
  // Read once at mount: the redirect is a full page load, the URL is stripped right after.
  const [returnedError, setReturnedError] = useState<string | null>(() => {
    const code = searchParams.get('error');
    return code === null ? null : toMessageKey(code, SETTINGS_ERROR_CODES);
  });
  const [stepUpDone, setStepUpDone] = useState(() => searchParams.get('stepup') === 'ok');
  const [pending, setPending] = useState<{ action: 'link' | 'unlink'; id: string } | null>(null);
  const [password, setPassword] = useState('');
  const [actionError, setActionError] = useState<Exclude<OidcActionError, 'stepup_required'> | null>(null);

  const hasPassword = account?.hasPassword !== false;
  const identities = account?.identities ?? [];

  // The identities of the store come from GET /auth/me: reload them when the
  // page opens, which also covers the return from a link flow.
  useEffect(() => {
    void refreshAccount().catch(() => undefined);
  }, []);

  // Drop what the callback redirect left in the URL once it is read. `linked`
  // is trusted only when it names a provider the instance really has, so it
  // waits for the providers.
  const linked = searchParams.get('linked');
  useEffect(() => {
    if (!searchParams.has('linked') && !searchParams.has('error') && !searchParams.has('stepup')) return;
    if (linked !== null) {
      if (!providersLoaded) return;
      const provider = providers.find((p) => p.id === linked);
      if (provider) toast.success(t('settings:security.connections.linked', { name: provider.name }));
    }
    setSearchParams({}, { replace: true });
  }, [searchParams, linked, setSearchParams, providers, providersLoaded, t]);

  const rows: ConnectionRow[] = providers.map((p) => ({
    id: p.id,
    name: p.name,
    configured: true,
    identity: identities.find((i) => i.provider === p.id),
  }));
  // Until the providers are known, an identity cannot be told from one of a removed provider.
  for (const identity of providersLoaded ? identities : []) {
    if (!rows.some((row) => row.id === identity.provider)) {
      rows.push({ id: identity.provider, name: identity.name, configured: false, identity });
    }
  }
  const linkedConfigured = rows.filter((row) => row.configured && row.identity);

  if (rows.length === 0) return null;

  // A password-less account keeps at least one linked, configured provider.
  const isLastMethod = (row: ConnectionRow) =>
    !hasPassword && row.configured && linkedConfigured.length <= 1;

  const closeDialog = () => {
    setPending(null);
    setPassword('');
  };

  const handleError = (err: unknown) => {
    const kind = classifyOidcActionError(err);
    if (kind === 'stepup_required') {
      setActionError(null);
      setStepUpDone(false);
      setReturnedError(null);
      closeDialog();
      onStepUpNeeded();
      return;
    }
    setActionError(kind);
    // A wrong password keeps the dialog open for another try.
    if (kind !== 'invalid_credentials') closeDialog();
  };

  const run = async (action: 'link' | 'unlink', id: string, proof?: string) => {
    setActionError(null);
    try {
      if (action === 'link') {
        const url = await link.mutateAsync({ id, password: proof });
        window.location.assign(url);
        return;
      }
      await unlink.mutateAsync({ id, password: proof });
      closeDialog();
      toast.success(t('settings:security.connections.unlinked'));
    } catch (err) {
      handleError(err);
    }
  };

  const start = (action: 'link' | 'unlink', id: string) => {
    setActionError(null);
    if (hasPassword) {
      setPending({ action, id });
      return;
    }
    void run(action, id);
  };

  const startStepUp = async (id: string) => {
    try {
      window.location.assign(await stepUp.mutateAsync(id));
    } catch (err) {
      setActionError(classifyOidcActionError(err) === 'unavailable' ? 'unavailable' : 'failed');
    }
  };

  const pendingRow = pending ? rows.find((row) => row.id === pending.id) : undefined;
  const busy = link.isPending || unlink.isPending;

  return (
    <SettingsSection title={t('settings:security.connections.title')}>
      <div className="flex flex-col gap-3">
        <div>
          <p className="text-sm font-semibold text-text-primary">
            {t('settings:security.connections.subtitle')}
          </p>
          <p className="text-text-secondary">{t('settings:security.connections.description')}</p>
        </div>

        {returnedError && (
          <p role="alert" className="text-sm text-error">
            {t(`common:${returnedError}`)}
          </p>
        )}

        {stepUpDone && (
          <p role="status" className="text-sm text-success">
            {t('settings:security.connections.stepUpDone')}
          </p>
        )}

        {stepUpNeeded && (
          <div role="alert" className="flex flex-col gap-2 rounded-md border border-border bg-surface-elevated p-3">
            <p className="text-sm text-text-primary">{t('settings:security.connections.stepUpPrompt')}</p>
            {linkedConfigured.length === 0 ? (
              <p className="text-sm text-error">{t('settings:security.connections.stepUpUnavailable')}</p>
            ) : (
              <div className="flex flex-wrap gap-2">
                {linkedConfigured.map((row) => (
                  <Button
                    key={row.id}
                    variant="primary"
                    size="sm"
                    isLoading={stepUp.isPending}
                    onClick={() => void startStepUp(row.id)}
                  >
                    {t('settings:security.connections.stepUpWith', { name: row.name })}
                  </Button>
                ))}
              </div>
            )}
          </div>
        )}

        {actionError && !pending && (
          <p role="alert" className="text-sm text-error">
            {t(`settings:${ACTION_ERROR_KEYS[actionError]}`)}
          </p>
        )}

        <ul className="flex flex-col divide-y divide-border rounded-lg border border-border bg-surface">
          {rows.map((row) => {
            const lastMethod = row.identity !== undefined && isLastMethod(row);
            return (
              <li key={row.id} className="flex flex-wrap items-center gap-3 px-4 py-2.5">
                <div className="flex min-w-0 flex-1 flex-col">
                  <span className="truncate text-sm font-medium text-text-primary">{row.name}</span>
                  <span className="truncate text-xs text-text-secondary">
                    {row.identity
                      ? (row.identity.email ?? t('settings:security.connections.connected'))
                      : t('settings:security.connections.notConnected')}
                    {!row.configured && ` · ${t('settings:security.connections.removed')}`}
                  </span>
                  {lastMethod && (
                    <span className="text-xs text-text-muted">
                      {t('settings:security.connections.lastMethod')}
                    </span>
                  )}
                </div>
                {row.identity ? (
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={lastMethod || busy || (!hasPassword && !providersLoaded)}
                    onClick={() => start('unlink', row.id)}
                    aria-label={t('settings:security.connections.unlinkAria', { name: row.name })}
                  >
                    {t('settings:security.connections.unlink')}
                  </Button>
                ) : (
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={busy}
                    onClick={() => start('link', row.id)}
                    aria-label={t('settings:security.connections.linkAria', { name: row.name })}
                  >
                    {t('settings:security.connections.link')}
                  </Button>
                )}
              </li>
            );
          })}
        </ul>
      </div>

      <ConfirmDialog
        open={pending !== null}
        onOpenChange={(open) => {
          if (!open) closeDialog();
        }}
        title={
          pending?.action === 'link'
            ? t('settings:security.connections.confirmLink.title', { name: pendingRow?.name })
            : t('settings:security.connections.confirmUnlink.title', { name: pendingRow?.name })
        }
        consequence={
          pending?.action === 'link'
            ? t('settings:security.connections.confirmLink.message')
            : t('settings:security.connections.confirmUnlink.message')
        }
        confirmLabel={
          pending?.action === 'link'
            ? t('settings:security.connections.link')
            : t('settings:security.connections.unlink')
        }
        cancelLabel={t('common:actions.cancel')}
        onConfirm={() => pending && void run(pending.action, pending.id, password)}
        isLoading={busy}
        confirmDisabled={password.length === 0}
      >
        <label className="mt-4 flex flex-col gap-1.5">
          <span className="text-sm font-medium text-text-primary">
            {t('settings:security.connections.passwordLabel')}
          </span>
          <input
            type="password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => {
              setPassword(e.target.value);
              setActionError(null);
            }}
            aria-invalid={actionError === 'invalid_credentials'}
            className="rounded-md border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
          />
        </label>
        {actionError && pending && (
          <p role="alert" className="mt-2 text-sm text-error">
            {t(`settings:${ACTION_ERROR_KEYS[actionError]}`)}
          </p>
        )}
      </ConfirmDialog>
    </SettingsSection>
  );
};
