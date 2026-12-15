import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'react-router-dom';
import { Button } from '@/components/ui/button';
import { CliConfirmRequest } from '../../../domain/entities/Account';
import { authApi } from '../../../infrastructure/api/authApi';

// Where the CLI listens: the only place this page ever navigates to, whatever the
// API answers.
const LOOPBACK_URL = /^http:\/\/(127\.0\.0\.1|\[::1\]):\d{1,5}\/\?/;

type State =
  | { kind: 'loading' }
  | { kind: 'ready'; request: CliConfirmRequest }
  | { kind: 'sending'; request: CliConfirmRequest }
  | { kind: 'done' }
  | { kind: 'error'; error: 'notFound' | 'unavailable' | 'failed' };

const toError = (err: unknown): 'notFound' | 'unavailable' | 'failed' => {
  const status = (err as { status?: number } | null)?.status;
  if (status === 404) return 'notFound';
  if (status === 503) return 'unavailable';
  return 'failed';
};

// The API redirects here after the provider login of an `ostra login --sso`, with
// the id of the pending request in the query. The browser has no session: it holds
// a cookie the API checks. Nothing is sent to the CLI before the user continues.
export const CliConfirmPage: React.FC = () => {
  const { t, i18n } = useTranslation('common');
  const [params] = useSearchParams();
  const req = params.get('req');
  const [loaded, setState] = useState<State>({ kind: 'loading' });
  // Without a request id there is nothing to look up.
  const state: State = useMemo(() => (req ? loaded : { kind: 'error', error: 'notFound' }), [req, loaded]);

  useEffect(() => {
    if (!req) return;
    let cancelled = false;
    authApi
      .lookupCliConfirm(req)
      .then((request) => {
        if (!cancelled) setState({ kind: 'ready', request });
      })
      .catch((err) => {
        if (!cancelled) setState({ kind: 'error', error: toError(err) });
      });
    return () => {
      cancelled = true;
    };
  }, [req]);

  const decide = useCallback(
    async (approve: boolean) => {
      if (!req || state.kind !== 'ready') return;
      setState({ kind: 'sending', request: state.request });
      try {
        const redirect = await authApi.decideCliConfirm(req, approve);
        if (!LOOPBACK_URL.test(redirect)) {
          setState({ kind: 'error', error: 'failed' });
          return;
        }
        setState({ kind: 'done' });
        window.location.href = redirect;
      } catch (err) {
        setState({ kind: 'error', error: toError(err) });
      }
    },
    [req, state],
  );

  const request = state.kind === 'ready' || state.kind === 'sending' ? state.request : null;

  return (
    <div className="relative flex min-h-screen w-full flex-col items-center justify-center p-4 bg-background">
      <div className="relative z-10 w-full max-w-sm flex flex-col gap-6">
        <div className="bg-surface border border-border rounded-lg p-8 w-full flex flex-col gap-6">
          {state.kind === 'loading' && (
            <p role="status" className="text-sm text-text-secondary font-sans text-center">
              {t('auth.cli.loading')}
            </p>
          )}

          {state.kind === 'done' && (
            <p role="status" className="text-sm text-text-primary font-sans text-center">
              {t('auth.cli.done')}
            </p>
          )}

          {state.kind === 'error' && (
            <p role="alert" className="text-sm text-error font-sans text-center">
              {t(`auth.cli.errors.${state.error}`)}
            </p>
          )}

          {request && (
            <>
              <h1 className="font-display text-xl font-bold text-text-primary text-center">
                {t('auth.cli.title', { username: request.username })}
              </h1>
              <dl className="flex flex-col gap-2 text-sm font-sans">
                {request.displayName && (
                  <div className="flex justify-between gap-4">
                    <dt className="text-text-muted">{t('auth.cli.name')}</dt>
                    <dd className="text-text-primary">{request.displayName}</dd>
                  </div>
                )}
                <div className="flex justify-between gap-4">
                  <dt className="text-text-muted">{t('auth.cli.provider')}</dt>
                  <dd className="text-text-primary">{request.provider}</dd>
                </div>
                <div className="flex justify-between gap-4">
                  <dt className="text-text-muted">{t('auth.cli.client')}</dt>
                  <dd className="text-text-primary">{request.client}</dd>
                </div>
                <div className="flex justify-between gap-4">
                  <dt className="text-text-muted">{t('auth.cli.requestedAt')}</dt>
                  <dd className="text-text-primary">{new Date(request.createdAt).toLocaleString(i18n.language)}</dd>
                </div>
              </dl>
              <p className="text-sm text-text-secondary font-sans leading-relaxed">{t('auth.cli.warning')}</p>
              <div className="flex gap-3">
                <Button
                  className="flex-1"
                  disabled={state.kind === 'sending'}
                  onClick={() => void decide(true)}
                >
                  {t('auth.cli.continue')}
                </Button>
                <Button
                  className="flex-1"
                  variant="outline"
                  disabled={state.kind === 'sending'}
                  onClick={() => void decide(false)}
                >
                  {t('auth.cli.cancel')}
                </Button>
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  );
};
