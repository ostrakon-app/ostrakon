import React, { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { authApi } from '../../../infrastructure/api/authApi';
import { devicePendingPath } from '../../../shared/utils/devicePending';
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
      const refreshed = await useAuthStore.getState().attemptRefresh().catch(() => false);
      if (!refreshed) {
        navigate('/auth/login?error=oidc_failed', { replace: true });
        return;
      }
      // The session exists from here: a failed account load must not bounce
      // the user to the login page, the app loads the account on its own.
      try {
        const generation = getSessionGeneration();
        const account = await authApi.getMe();
        if (generation === getSessionGeneration()) useAuthStore.getState().setAccount(account);
      } catch {
        // Ignored on purpose, see above.
      }
      navigate(devicePendingPath() ?? '/', { replace: true });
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
