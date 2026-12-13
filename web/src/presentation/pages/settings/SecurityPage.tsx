import { KeyRound, Trash2 } from 'lucide-react';
import React, { useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { SettingsSection } from '@/presentation/components/features/settings';
import { Button } from '@/presentation/components/ui/Button';
import { ConfirmDialog } from '@/presentation/components/ui/ConfirmDialog';
import { useChangePassword } from '@/presentation/hooks/useAuth';
import { useLoginHistory, useRevokeSession, useSessions } from '@/presentation/hooks/useSessions';
import { endSession, useAuthStore } from '@/presentation/stores/authStore';
import {
  MAX_PASSWORD_BYTES,
  MIN_PASSWORD_BYTES,
  utf8ByteLength,
} from '@/presentation/viewModels/useRegisterViewModel';
import type { ChangePasswordError } from '@/shared/useCases/auth';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { formatUserAgent } from '@/shared/utils/userAgent';
import { ConnectionsSection } from './ConnectionsSection';

export const SecurityPage: React.FC = () => {
  const { t } = useTranslation(['settings', 'common']);
  const account = useAuthStore((state) => state.account);
  const navigate = useNavigate();
  const { mutateAsync: changePassword, isPending: isChanging } = useChangePassword();
  // An action on the account needs a step-up first (accounts without a password).
  const [stepUpNeeded, setStepUpNeeded] = useState(false);
  const onStepUpNeeded = useCallback(() => setStepUpNeeded(true), []);

  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [error, setError] = useState<ChangePasswordError | 'mismatch' | null>(null);

  const hasPassword = account?.hasPassword !== false;
  const newPasswordBytes = utf8ByteLength(newPassword);
  const newPasswordInvalid =
    newPassword.length > 0 &&
    (newPasswordBytes < MIN_PASSWORD_BYTES || newPasswordBytes > MAX_PASSWORD_BYTES);
  const passwordMismatch = confirmPassword.length > 0 && newPassword !== confirmPassword;

  const canSubmit =
    (!hasPassword || currentPassword.length > 0) &&
    newPasswordBytes >= MIN_PASSWORD_BYTES &&
    newPasswordBytes <= MAX_PASSWORD_BYTES &&
    newPassword === confirmPassword;

  const handleChangePassword = async (event: React.FormEvent) => {
    event.preventDefault();
    setError(null);

    if (newPassword !== confirmPassword) {
      setError('mismatch');
      return;
    }

    const result = await changePassword({ currentPassword, newPassword });
    if (result.success && !hasPassword) {
      // Setting the first password ends every session, this one included.
      toast.success(t('settings:security.password.setSuccess'));
      endSession();
      navigate('/auth/login');
      return;
    }
    if (result.success) {
      setCurrentPassword('');
      setNewPassword('');
      setConfirmPassword('');
      toast.success(t('settings:security.password.success'));
      return;
    }
    if (result.error === 'stepup_required') {
      setStepUpNeeded(true);
      return;
    }
    setError(result.error ?? 'failed');
  };

  return (
    <div className="flex flex-col gap-4">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-text-primary">
          {t('settings:security.title')}
        </h1>
        <p className="mt-0.5 text-text-secondary">{t('settings:security.description')}</p>
      </div>

      <SettingsSection title={t('settings:security.auth.title')}>
        <div className="flex flex-col gap-3">
          <div>
            <p className="text-sm font-semibold text-text-primary">
              {hasPassword
                ? t('settings:security.password.title')
                : t('settings:security.password.setTitle')}
            </p>
            <p className="text-text-secondary">
              {hasPassword
                ? t('settings:security.password.description')
                : t('settings:security.password.setDescription')}
            </p>
          </div>

          <form onSubmit={(e) => void handleChangePassword(e)} className="flex max-w-sm flex-col gap-3">
            {!hasPassword && (
              <p className="text-sm text-text-secondary">
                {t('settings:security.password.setWarning')}
              </p>
            )}
            {hasPassword && (
              <label className="flex flex-col gap-1.5">
                <span className="text-sm font-medium text-text-primary">
                  {t('settings:security.password.currentLabel')}
                </span>
                <input
                  id="current-password"
                  type="password"
                  autoComplete="current-password"
                  value={currentPassword}
                  onChange={(e) => {
                    setCurrentPassword(e.target.value);
                    if (error === 'invalid_credentials') setError(null);
                  }}
                  aria-invalid={error === 'invalid_credentials'}
                  className="rounded-md border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
                />
              </label>
            )}

            <label className="flex flex-col gap-1.5">
              <span className="text-sm font-medium text-text-primary">
                {t('settings:security.password.newLabel')}
              </span>
              <input
                id="new-password"
                type="password"
                autoComplete="new-password"
                value={newPassword}
                onChange={(e) => {
                  setNewPassword(e.target.value);
                  if (error === 'invalid_password' || error === 'mismatch') setError(null);
                }}
                aria-invalid={newPasswordInvalid || error === 'invalid_password'}
                className="rounded-md border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
              />
              <span className={`text-xs ${newPasswordInvalid ? 'text-error' : 'text-text-muted'}`}>
                {t('settings:security.password.hint', { min: MIN_PASSWORD_BYTES })}
              </span>
            </label>

            <label className="flex flex-col gap-1.5">
              <span className="text-sm font-medium text-text-primary">
                {t('settings:security.password.confirmLabel')}
              </span>
              <input
                id="confirm-new-password"
                type="password"
                autoComplete="new-password"
                value={confirmPassword}
                onChange={(e) => {
                  setConfirmPassword(e.target.value);
                  if (error === 'mismatch') setError(null);
                }}
                aria-invalid={passwordMismatch || error === 'mismatch'}
                className="rounded-md border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
              />
            </label>

            {(passwordMismatch || error) && (
              <p role="alert" className="text-sm text-error">
                {passwordMismatch || error === 'mismatch'
                  ? t('settings:security.password.mismatch')
                  : error === 'invalid_credentials'
                    ? t('settings:security.password.invalidCurrent')
                    : error === 'invalid_password'
                      ? t('settings:security.password.invalidNew', { min: MIN_PASSWORD_BYTES })
                      : t('settings:security.password.error')}
              </p>
            )}

            <Button
              type="submit"
              variant="outline"
              className="self-start"
              disabled={!canSubmit || isChanging}
              isLoading={isChanging}
              icon={<KeyRound className="size-4" />}
            >
              {hasPassword
                ? t('settings:security.password.submit')
                : t('settings:security.password.setSubmit')}
            </Button>
          </form>
        </div>
      </SettingsSection>

      <ConnectionsSection
        stepUpNeeded={stepUpNeeded}
        onStepUpNeeded={onStepUpNeeded}
      />

      <SessionsSection />

      <LoginHistorySection />
    </div>
  );
};

const SESSION_GRID = 'grid-cols-[minmax(180px,1fr)_130px_150px_150px_90px]';
const HISTORY_GRID = 'grid-cols-[150px_150px_minmax(180px,1fr)_130px_90px]';

const SectionHeader: React.FC<{ subtitle: string; description: string }> = ({ subtitle, description }) => (
  <div>
    <p className="text-sm font-semibold text-text-primary">{subtitle}</p>
    <p className="text-text-secondary">{description}</p>
  </div>
);

const InlineError: React.FC<{ message: string; onRetry: () => void; isRetrying?: boolean }> = ({
  message,
  onRetry,
  isRetrying,
}) => {
  const { t } = useTranslation('common');
  return (
    <div role="alert" className="flex flex-wrap items-center gap-2.5">
      <span className="text-sm text-error">{message}</span>
      <Button variant="outline" size="sm" onClick={onRetry} isLoading={isRetrying}>
        {t('errorState.retry')}
      </Button>
    </div>
  );
};

const TableMessage: React.FC<{ children: React.ReactNode; tone?: 'default' | 'error' }> = ({
  children,
  tone = 'default',
}) => (
  <div className={`px-4 py-6 text-center text-sm ${tone === 'error' ? 'text-error' : 'text-text-secondary'}`}>
    {children}
  </div>
);

const SessionsSection: React.FC = () => {
  const { t } = useTranslation(['settings', 'common']);
  const { format: formatDate } = useDateFormatter();
  const { data: sessions = [], isLoading, isError, isFetching, refetch } = useSessions();
  // A failed refetch keeps the cached list: only a failure with nothing to show is a full error.
  const hasSessions = sessions.length > 0;
  const { mutate: revokeSession, isPending: isRevoking } = useRevokeSession();
  const [revokingId, setRevokingId] = useState<string | null>(null);

  // The current session has no Revoke button: revoking it would kill the
  // refresh token of the browser the user is on while its access token lives on.
  const handleRevoke = () => {
    if (!revokingId) return;
    revokeSession(revokingId, {
      onSuccess: () => setRevokingId(null),
      onError: () => {
        setRevokingId(null);
        toast.error(t('settings:security.sessions.revokeError'));
      },
    });
  };

  return (
    <SettingsSection title={t('settings:security.sessions.title')}>
      <div className="flex flex-col gap-2.5">
        <SectionHeader
          subtitle={t('settings:security.sessions.subtitle')}
          description={t('settings:security.sessions.description')}
        />

        <div className="overflow-x-auto rounded-lg border border-border bg-surface">
          <div className="min-w-[660px]">
            <div className={`grid ${SESSION_GRID} gap-3 border-b border-border px-4 py-2.5 text-xs font-medium uppercase tracking-widest text-text-secondary`}>
              <div>{t('settings:security.sessions.columns.device')}</div>
              <div>{t('settings:security.sessions.columns.ip')}</div>
              <div>{t('settings:security.sessions.columns.lastActive')}</div>
              <div>{t('settings:security.sessions.columns.created')}</div>
              <div />
            </div>

            {isLoading && <TableMessage>{t('settings:security.sessions.loading')}</TableMessage>}
            {isError && !hasSessions && (
              <TableMessage tone="error">{t('settings:security.sessions.error')}</TableMessage>
            )}
            {!isLoading && !isError && sessions.length === 0 && (
              <TableMessage>{t('settings:security.sessions.empty')}</TableMessage>
            )}

            {!isLoading &&
              sessions.map((session) => (
                <div
                  key={session.id}
                  className={`grid ${SESSION_GRID} items-center gap-3 border-t border-border px-4 py-2.5`}
                >
                  <div className="flex min-w-0 items-center gap-2">
                    <span
                      className="truncate text-sm font-medium text-text-primary"
                      title={session.device}
                    >
                      {formatUserAgent(session.device, t('settings:security.sessions.unknownDevice'))}
                    </span>
                    {session.current && (
                      <span className="shrink-0 rounded border border-success px-1.5 py-0.5 text-xs font-medium text-success">
                        {t('settings:security.sessions.current')}
                      </span>
                    )}
                  </div>
                  <div className="truncate font-mono text-xs text-text-secondary">{session.ip}</div>
                  <div className="text-sm text-text-secondary">{formatDate(session.lastSeenAt)}</div>
                  <div className="text-sm text-text-secondary">{formatDate(session.createdAt)}</div>
                  <div className="flex items-center justify-end">
                    {!session.current && (
                      <button
                        type="button"
                        onClick={() => setRevokingId(session.id)}
                        title={t('settings:security.sessions.revoke')}
                        aria-label={t('settings:security.sessions.revoke')}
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

        {isError && hasSessions && (
          <InlineError
            message={t('settings:security.sessions.refreshError')}
            onRetry={() => refetch()}
            isRetrying={isFetching}
          />
        )}
      </div>

      <ConfirmDialog
        open={revokingId !== null}
        onOpenChange={(open) => {
          if (!open) setRevokingId(null);
        }}
        title={t('settings:security.sessions.confirmRevoke.title')}
        consequence={t('settings:security.sessions.confirmRevoke.message')}
        confirmLabel={t('settings:security.sessions.revoke')}
        cancelLabel={t('common:actions.cancel')}
        onConfirm={handleRevoke}
        isLoading={isRevoking}
      />
    </SettingsSection>
  );
};

const LoginHistorySection: React.FC = () => {
  const { t } = useTranslation(['settings', 'common']);
  const { format: formatDate } = useDateFormatter();
  const {
    data,
    isLoading,
    isError,
    isFetchNextPageError,
    hasNextPage,
    fetchNextPage,
    isFetchingNextPage,
    isFetching,
    refetch,
  } = useLoginHistory();
  const events = data?.pages.flatMap((page) => page.events) ?? [];
  // Pages already loaded stay visible when a later fetch fails.
  const hasEvents = events.length > 0;

  return (
    <SettingsSection title={t('settings:security.loginHistory.title')}>
      <div className="flex flex-col gap-2.5">
        <SectionHeader
          subtitle={t('settings:security.loginHistory.subtitle')}
          description={t('settings:security.loginHistory.description')}
        />

        <div className="overflow-x-auto rounded-lg border border-border bg-surface">
          <div className="min-w-[660px]">
            <div className={`grid ${HISTORY_GRID} gap-3 border-b border-border px-4 py-2.5 text-xs font-medium uppercase tracking-widest text-text-secondary`}>
              <div>{t('settings:security.loginHistory.columns.date')}</div>
              <div>{t('settings:security.loginHistory.columns.event')}</div>
              <div>{t('settings:security.loginHistory.columns.device')}</div>
              <div>{t('settings:security.loginHistory.columns.ip')}</div>
              <div>{t('settings:security.loginHistory.columns.status')}</div>
            </div>

            {isLoading && <TableMessage>{t('settings:security.loginHistory.loading')}</TableMessage>}
            {isError && !hasEvents && (
              <TableMessage tone="error">{t('settings:security.loginHistory.error')}</TableMessage>
            )}
            {!isLoading && !isError && events.length === 0 && (
              <TableMessage>{t('settings:security.loginHistory.empty')}</TableMessage>
            )}

            {!isLoading &&
              events.map((event) => (
                <div
                  key={event.id}
                  className={`grid ${HISTORY_GRID} items-center gap-3 border-t border-border px-4 py-2.5`}
                >
                  <div className="text-sm text-text-secondary">{formatDate(event.createdAt)}</div>
                  <div className="truncate text-sm text-text-primary">
                    {t(`settings:security.loginHistory.events.${event.eventType}`, {
                      defaultValue: event.eventType,
                    })}
                  </div>
                  <div className="truncate text-sm text-text-secondary" title={event.device}>
                    {formatUserAgent(event.device, t('settings:security.sessions.unknownDevice'))}
                  </div>
                  <div className="truncate font-mono text-xs text-text-secondary">{event.ip}</div>
                  <div className={`text-sm font-medium ${event.success ? 'text-success' : 'text-error'}`}>
                    {event.success
                      ? t('settings:security.loginHistory.success')
                      : t('settings:security.loginHistory.failure')}
                  </div>
                </div>
              ))}
          </div>
        </div>

        {isError && hasEvents && (
          <InlineError
            message={t('settings:security.loginHistory.loadMoreError')}
            onRetry={() => (isFetchNextPageError ? fetchNextPage() : refetch())}
            isRetrying={isFetchingNextPage || isFetching}
          />
        )}

        {hasNextPage && !isError && (
          <Button
            variant="outline"
            className="self-start"
            onClick={() => fetchNextPage()}
            isLoading={isFetchingNextPage}
          >
            {t('settings:security.loginHistory.loadMore')}
          </Button>
        )}
      </div>
    </SettingsSection>
  );
};
