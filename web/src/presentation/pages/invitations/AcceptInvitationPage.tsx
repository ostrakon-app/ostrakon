import { CheckCircle2, AlertCircle, Mail } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams, useNavigate } from 'react-router-dom';
import { useAuthStore } from '../../stores/authStore';
import { Button } from '../../components/ui/Button';
import { useAcceptInvitation } from '../../hooks/useInvitations';

type AcceptState = 'loading' | 'ready' | 'accepting' | 'success' | 'error';

export const AcceptInvitationPage: React.FC = () => {
  const { token } = useParams<{ token: string }>();
  const navigate = useNavigate();
  const { t } = useTranslation('common');
  const acceptInvitation = useAcceptInvitation();
  const [state, setState] = useState<AcceptState>('ready');
  const [errorMessage, setErrorMessage] = useState<string>('');

  const handleAccept = async () => {
    if (!token) return;

    const accessToken = useAuthStore.getState().accessToken;
    if (!accessToken) {
      navigate(`/auth/login?redirect=/invitations/${token}`);
      return;
    }

    setState('accepting');
    try {
      await acceptInvitation.mutateAsync(token);
      setState('success');
    } catch (error) {
      setState('error');
      if (error instanceof Error) {
        if (error.message.includes('expired') || error.message.includes('used')) {
          setErrorMessage(t('invitation.error.expiredOrUsed'));
        } else if (error.message.includes('Session expired')) {
          navigate(`/auth/login?redirect=/invitations/${token}`);
          return;
        } else {
          setErrorMessage(t('invitation.error.failed'));
        }
      } else {
        setErrorMessage(t('invitation.error.unexpected'));
      }
    }
  };

  const handleGoToDashboard = () => {
    navigate('/dashboard');
  };

  const handleGoToLogin = () => {
    navigate('/login');
  };

  // Render based on state
  if (state === 'success') {
    return (
      <div className="min-h-screen bg-background flex items-center justify-center p-4">
        <div className="w-full max-w-md text-center space-y-6">
          <div className="flex items-center justify-center size-20 mx-auto rounded-full bg-success/10 text-success">
            <CheckCircle2 className="w-8 h-8" />
          </div>
          <div>
            <h1 className="text-text-primary text-2xl font-bold mb-2">{t('invitation.accepted.title')}</h1>
            <p className="text-text-secondary">
              {t('invitation.accepted.description')}
            </p>
          </div>
          <Button variant="primary" onClick={handleGoToDashboard} fullWidth>
            {t('actions.goToDashboard')}
          </Button>
        </div>
      </div>
    );
  }

  if (state === 'error') {
    return (
      <div className="min-h-screen bg-background flex items-center justify-center p-4">
        <div className="w-full max-w-md text-center space-y-6">
          <div className="flex items-center justify-center size-20 mx-auto rounded-full bg-error/10 text-error">
            <AlertCircle className="w-8 h-8" />
          </div>
          <div>
            <h1 className="text-text-primary text-2xl font-bold mb-2">{t('invitation.error.title')}</h1>
            <p className="text-text-secondary">{errorMessage}</p>
          </div>
          <div className="flex gap-3">
            <Button variant="ghost" onClick={() => navigate(-1)} className="flex-1">
              {t('actions.goBack')}
            </Button>
            {errorMessage.includes('logged in') && (
              <Button variant="primary" onClick={handleGoToLogin} className="flex-1">
                {t('actions.logIn')}
              </Button>
            )}
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-background flex items-center justify-center p-4">
      <div className="w-full max-w-md text-center space-y-6">
        <div className="flex items-center justify-center size-20 mx-auto rounded-full bg-primary/10 text-primary">
          <Mail className="w-8 h-8" />
        </div>
        <div>
          <h1 className="text-text-primary text-2xl font-bold mb-2">{t('invitation.title')}</h1>
          <p className="text-text-secondary">
            {t('invitation.description')}
          </p>
        </div>
        <div className="bg-surface rounded-xl border border-border p-4">
          <p className="text-text-muted text-xs mb-1">{t('invitation.invitationToken')}</p>
          <p className="text-text-primary font-mono text-sm truncate">{token}</p>
        </div>
        <div className="flex gap-3">
          <Button variant="ghost" onClick={() => navigate(-1)} className="flex-1">
            {t('actions.cancel')}
          </Button>
          <Button
            variant="primary"
            onClick={handleAccept}
            isLoading={state === 'accepting'}
            className="flex-1"
          >
            {t('actions.acceptInvitation')}
          </Button>
        </div>
      </div>
    </div>
  );
};
