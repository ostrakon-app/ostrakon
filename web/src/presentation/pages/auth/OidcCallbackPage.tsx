import React, { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { authApi } from '../../../infrastructure/api/authApi';
import { getSessionGeneration, useAuthStore } from '../../stores/authStore';

// The API redirects here after an OIDC login and has already set the refresh
// cookie: the page trades it for an access token like any page load does.
export const OidcCallbackPage: React.FC = () => {
  const { t } = useTranslation('common');
  const navigate = useNavigate();
  const started = useRef(false);

  useEffect(() => {
    if (started.current) return;
    started.current = true;

    const run = async () => {
      try {
        const refreshed = await useAuthStore.getState().attemptRefresh();
        if (!refreshed) throw new Error('refresh failed');
        const generation = getSessionGeneration();
        const account = await authApi.getMe();
        if (generation === getSessionGeneration()) useAuthStore.getState().setAccount(account);
        navigate('/', { replace: true });
      } catch {
        navigate('/auth/login?error=oidc_failed', { replace: true });
      }
    };
    void run();
  }, [navigate]);

  return (
    <div className="flex min-h-screen w-full items-center justify-center bg-background p-4">
      <p role="status" className="text-sm text-text-secondary font-sans">
        {t('auth.oidc.signingIn')}
      </p>
    </div>
  );
};
