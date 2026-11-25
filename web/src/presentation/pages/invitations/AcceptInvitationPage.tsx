import { AlertCircle, Building2, CheckCircle2, Mail } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router-dom';
import { Button, Spinner } from '@/presentation/components/ui';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { useAcceptInvitation } from '../../hooks/useInvitations';
import { useIsAuthenticated } from '../../hooks/useIsAuthenticated';
import { useAcceptTenantInvitation, useTenantInvitationPreview } from '../../hooks/useTenants';
import { useAuthStore } from '../../stores/authStore';

type AcceptState = 'ready' | 'accepting' | 'success' | 'error';
type ErrorKind = 'expired' | 'used' | 'alreadyMember' | 'notLoggedIn' | 'generic';

const deriveErrorKind = (message: string): ErrorKind => {
  if (message.includes('expired')) return 'expired';
  if (message.includes('used')) return 'used';
  if (message.includes('already')) return 'alreadyMember';
  if (message.includes('Session expired')) return 'notLoggedIn';
  return 'generic';
};

const isNotFound = (message: string): boolean => message.toLowerCase().includes('not found');

// Trigger-sharing invitations still land on /invitations/:token but have no
// preview endpoint. When the tenant preview 404s we fall back to this card.
const TriggerInvitationCard: React.FC<{ token: string }> = ({ token }) => {
  const { t } = useTranslation('common');
  const navigate = useNavigate();
  const accessToken = useAuthStore((state) => state.accessToken);
  const acceptInvitation = useAcceptInvitation();
  const [state, setState] = useState<AcceptState>('ready');
  const [errorMessage, setErrorMessage] = useState('');

  const handleAccept = async () => {
    if (!accessToken) {
      navigate(`/auth/login?redirect=/invitations/${token}`);
      return;
    }

    setState('accepting');
    try {
      await acceptInvitation.mutateAsync(token);
      setState('success');
    } catch (error) {
      const message = error instanceof Error ? error.message : '';
      if (message.includes('Session expired')) {
        navigate(`/auth/login?redirect=/invitations/${token}`);
        return;
      }
      setState('error');
      setErrorMessage(
        message.includes('expired') || message.includes('used')
          ? t('invitation.error.expiredOrUsed')
          : t('invitation.error.failed'),
      );
    }
  };

  if (state === 'success') {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background p-4">
        <div className="w-full max-w-md space-y-6 text-center">
          <div className="mx-auto flex size-20 items-center justify-center rounded-full bg-success/10 text-success">
            <CheckCircle2 className="h-8 w-8" />
          </div>
          <div>
            <h1 className="mb-2 text-2xl font-bold text-text-primary">{t('invitation.accepted.title')}</h1>
            <p className="text-text-secondary">{t('invitation.accepted.description')}</p>
          </div>
          <Button variant="primary" fullWidth onClick={() => navigate('/dashboard')}>
            {t('actions.goToDashboard')}
          </Button>
        </div>
      </div>
    );
  }

  if (state === 'error') {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background p-4">
        <div className="w-full max-w-md space-y-6 text-center">
          <div className="mx-auto flex size-20 items-center justify-center rounded-full bg-error/10 text-error">
            <AlertCircle className="h-8 w-8" />
          </div>
          <div>
            <h1 className="mb-2 text-2xl font-bold text-text-primary">{t('invitation.error.title')}</h1>
            <p className="text-text-secondary">{errorMessage}</p>
          </div>
          <Button variant="ghost" fullWidth onClick={() => navigate('/')}>
            {t('actions.goBack')}
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-background p-4">
      <div className="w-full max-w-md space-y-6 text-center">
        <div className="mx-auto flex size-20 items-center justify-center rounded-full bg-primary/10 text-primary-text">
          <Mail className="h-8 w-8" />
        </div>
        <div>
          <h1 className="mb-2 text-2xl font-bold text-text-primary">{t('invitation.title')}</h1>
          <p className="text-text-secondary">{t('invitation.description')}</p>
        </div>
        <div className="rounded-lg border border-border bg-surface p-4">
          <p className="mb-1 text-xs text-text-secondary">{t('invitation.invitationToken')}</p>
          <p className="truncate font-mono text-sm text-text-primary">{token}</p>
        </div>
        <div className="flex gap-3">
          <Button variant="ghost" className="flex-1" onClick={() => navigate('/')}>
            {t('actions.cancel')}
          </Button>
          <Button
            variant="primary"
            className="flex-1"
            onClick={() => void handleAccept()}
            isLoading={state === 'accepting'}
          >
            {t('actions.acceptInvitation')}
          </Button>
        </div>
      </div>
    </div>
  );
};

export const AcceptInvitationPage: React.FC = () => {
  const { token } = useParams<{ token: string }>();
  const navigate = useNavigate();
  const { t } = useTranslation('organizations');
  const { format: formatDate } = useDateFormatter();
  const accessToken = useAuthStore((state) => state.accessToken);
  const hasHydrated = useAuthStore((state) => state._hasHydrated);
  const isRefreshing = useAuthStore((state) => state.isRefreshing);
  const isAuthenticated = useIsAuthenticated();
  const preview = useTenantInvitationPreview(token ?? '', isAuthenticated);
  const acceptInvitation = useAcceptTenantInvitation();

  const [acceptState, setAcceptState] = useState<AcceptState>('ready');
  const [errorKind, setErrorKind] = useState<ErrorKind>('generic');

  const handleAccept = async () => {
    if (!token) return;

    if (!accessToken) {
      setErrorKind('notLoggedIn');
      setAcceptState('error');
      return;
    }

    setAcceptState('accepting');
    try {
      await acceptInvitation.mutateAsync(token);
      setAcceptState('success');
    } catch (error) {
      const message = error instanceof Error ? error.message : '';
      if (message.includes('Session expired')) {
        navigate(`/auth/login?redirect=/invitations/${token}`);
        return;
      }
      setErrorKind(deriveErrorKind(message));
      setAcceptState('error');
    }
  };

  const errorText: Record<ErrorKind, string> = {
    expired: t('invite.errorExpired'),
    used: t('invite.errorUsed'),
    alreadyMember: t('invite.errorAlreadyMember'),
    notLoggedIn: t('invite.errorNotLoggedIn'),
    generic: t('invite.errorGeneric'),
  };

  if (!token) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background p-4">
        <div className="w-full max-w-md space-y-6 text-center">
          <div className="mx-auto flex size-20 items-center justify-center rounded-full bg-error/10 text-error">
            <AlertCircle className="h-8 w-8" />
          </div>
          <div>
            <h1 className="mb-2 text-2xl font-bold text-text-primary">{t('invite.errorTitle')}</h1>
            <p className="text-text-secondary">{t('invite.errorGeneric')}</p>
          </div>
          <Button variant="ghost" fullWidth onClick={() => navigate('/')}>
            {t('invite.goBack')}
          </Button>
        </div>
      </div>
    );
  }

  // The preview needs a logged-in account: wait for the session to settle, then
  // send a logged-out visitor to log in or register and back here.
  if (!hasHydrated || isRefreshing) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background p-4 text-text-secondary">
        <Spinner />
      </div>
    );
  }

  if (!isAuthenticated) {
    const redirect = encodeURIComponent(`/invitations/${token}`);
    return (
      <div className="flex min-h-screen items-center justify-center bg-background p-4">
        <div className="w-full max-w-md space-y-6 text-center">
          <div className="mx-auto flex size-20 items-center justify-center rounded-full bg-primary/10 text-primary-text">
            <Mail className="h-8 w-8" />
          </div>
          <div>
            <h1 className="mb-2 text-2xl font-bold text-text-primary">{t('invite.loginRequiredTitle')}</h1>
            <p className="text-text-secondary">{t('invite.loginRequiredBody')}</p>
          </div>
          <div className="flex flex-col gap-3 sm:flex-row">
            <Button
              variant="ghost"
              className="flex-1"
              onClick={() => navigate(`/auth/generate?redirect=${redirect}`)}
            >
              {t('invite.createAccount')}
            </Button>
            <Button
              variant="primary"
              className="flex-1"
              onClick={() => navigate(`/auth/login?redirect=${redirect}`)}
            >
              {t('invite.logIn')}
            </Button>
          </div>
        </div>
      </div>
    );
  }

  if (preview.isLoading) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background p-4 text-text-secondary">
        <Spinner />
      </div>
    );
  }

  if (preview.isError) {
    const message = preview.error?.message ?? '';
    if (isNotFound(message)) {
      return <TriggerInvitationCard token={token} />;
    }

    const kind = deriveErrorKind(message);
    return (
      <div className="flex min-h-screen items-center justify-center bg-background p-4">
        <div className="w-full max-w-md space-y-6 text-center">
          <div className="mx-auto flex size-20 items-center justify-center rounded-full bg-error/10 text-error">
            <AlertCircle className="h-8 w-8" />
          </div>
          <div>
            <h1 className="mb-2 text-2xl font-bold text-text-primary">{t('invite.errorTitle')}</h1>
            <p className="text-text-secondary">{errorText[kind]}</p>
          </div>
          <Button variant="ghost" fullWidth onClick={() => navigate('/')}>
            {t('invite.goBack')}
          </Button>
        </div>
      </div>
    );
  }

  if (acceptState === 'success') {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background p-4">
        <div className="w-full max-w-md space-y-6 text-center">
          <div className="mx-auto flex size-20 items-center justify-center rounded-full bg-success/10 text-success">
            <CheckCircle2 className="h-8 w-8" />
          </div>
          <div>
            <h1 className="mb-2 text-2xl font-bold text-text-primary">{t('invite.successTitle')}</h1>
            <p className="text-text-secondary">
              {t('invite.successBody', { name: preview.data?.tenantName ?? '' })}
            </p>
          </div>
          <Button
            variant="primary"
            onClick={() => navigate(`/orgs/${preview.data?.tenantId ?? ''}`)}
            fullWidth
          >
            {t('invite.openOrganization')}
          </Button>
        </div>
      </div>
    );
  }

  if (acceptState === 'error') {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background p-4">
        <div className="w-full max-w-md space-y-6 text-center">
          <div className="mx-auto flex size-20 items-center justify-center rounded-full bg-error/10 text-error">
            <AlertCircle className="h-8 w-8" />
          </div>
          <div>
            <h1 className="mb-2 text-2xl font-bold text-text-primary">{t('invite.errorTitle')}</h1>
            <p className="text-text-secondary">{errorText[errorKind]}</p>
          </div>
          <div className="flex justify-center gap-3">
            <Button variant="ghost" onClick={() => navigate('/')} className="flex-1">
              {t('invite.goBack')}
            </Button>
            {errorKind === 'notLoggedIn' && (
              <Button
                variant="primary"
                onClick={() => navigate(`/auth/login?redirect=/invitations/${token}`)}
                className="flex-1"
              >
                {t('invite.logIn')}
              </Button>
            )}
          </div>
        </div>
      </div>
    );
  }

  const invitation = preview.data;

  return (
    <div className="flex min-h-screen items-center justify-center bg-background p-4">
      <div className="w-full max-w-md space-y-4">
        <div className="overflow-hidden rounded-lg border border-border bg-surface">
          <div className="flex flex-col items-center gap-3 px-6 py-6 text-center">
            <div className="flex size-14 items-center justify-center rounded-lg bg-primary text-primary-fg">
              <Building2 className="h-7 w-7" />
            </div>
            <div>
              <h1 className="text-lg font-bold text-text-primary">{t('invite.title')}</h1>
              <p className="text-text-secondary">
                {t('invite.subtitle', {
                  name: invitation?.tenantName ?? '',
                  role: invitation ? t(`roles.${invitation.role}`) : '',
                })}
              </p>
            </div>
          </div>

          <div className="flex flex-col gap-2 border-t border-border px-6 py-3.5">
            {invitation?.inviterDisplayName && (
              <div className="flex items-center justify-between gap-3">
                <span className="text-text-secondary">{t('invite.invitedBy')}</span>
                <span className="break-all text-right font-mono text-xs text-text-primary">
                  {invitation.inviterDisplayName}
                </span>
              </div>
            )}
            <div className="flex items-center justify-between gap-3">
              <span className="text-text-secondary">{t('invite.organization')}</span>
              <span className="font-mono text-xs text-text-primary">{invitation?.tenantName}</span>
            </div>
            <div className="flex items-center justify-between gap-3">
              <span className="text-text-secondary">{t('invite.role')}</span>
              <span className="font-mono text-xs text-text-primary">
                {invitation ? t(`roles.${invitation.role}`) : ''}
              </span>
            </div>
            <div className="flex items-center justify-between gap-3">
              <span className="text-text-secondary">{t('invite.expires')}</span>
              <span className="font-mono text-xs text-text-primary">
                {invitation ? formatDate(invitation.expiresAt) : ''}
              </span>
            </div>
          </div>

          <div className="flex justify-end gap-2 border-t border-border px-6 py-3.5">
            <Button variant="ghost" onClick={() => navigate('/')}>
              {t('invite.decline')}
            </Button>
            <Button
              variant="primary"
              onClick={() => void handleAccept()}
              isLoading={acceptState === 'accepting'}
            >
              {t('invite.accept')}
            </Button>
          </div>
        </div>
      </div>
    </div>
  );
};
