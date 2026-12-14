import { AlertCircle, CheckCircle2, ShieldAlert, Terminal, XCircle } from 'lucide-react';
import React, { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { Input } from '@/components/ui/input';
import { Button, Spinner } from '@/presentation/components/ui';
import { deviceApi, type DeviceRequest } from '../../../infrastructure/api/deviceApi';
import type { HttpError } from '../../../infrastructure/api/httpClient';
import {
  clearDevicePending,
  formatDeviceCode,
  isCompleteDeviceCode,
  peekDevicePending,
  saveDevicePending,
} from '../../../shared/utils/devicePending';
import { formatUserAgent } from '../../../shared/utils/userAgent';
import { useIsAuthenticated } from '../../hooks/useIsAuthenticated';
import { useAuthStore } from '../../stores/authStore';

type Step = 'code' | 'details' | 'approved' | 'denied';

// Maps an API failure to a key of device.errors.
const errorKey = (error: unknown): string => {
  const http = error as HttpError;
  const code = typeof http?.data?.error === 'string' ? http.data.error : '';
  switch (code) {
    case 'device_code_not_found':
      return 'notFound';
    case 'session_required':
      return 'sessionRequired';
    case 'account_not_found':
      return 'accountNotFound';
    case 'rate_limited':
      return 'rateLimited';
    case 'device_flow_disabled':
      return 'disabled';
    default:
      return http?.status === 503 ? 'unavailable' : 'generic';
  }
};

const Shell: React.FC<{ children: React.ReactNode }> = ({ children }) => (
  <div className="flex min-h-screen items-center justify-center bg-background p-4">
    <div className="w-full max-w-md space-y-4">{children}</div>
  </div>
);

const Row: React.FC<{ label: string; value: string; mono?: boolean }> = ({ label, value, mono = true }) => (
  <div className="flex items-center justify-between gap-3">
    <span className="text-text-secondary">{label}</span>
    <span className={`break-all text-right text-xs text-text-primary ${mono ? 'font-mono' : ''}`}>{value}</span>
  </div>
);

// Confirms a CLI login (ostra login --sso --device). The code comes from the
// link the CLI printed (?code=), from a code kept across a login, or is typed.
export const DevicePage: React.FC = () => {
  const { t } = useTranslation('common');
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const hasHydrated = useAuthStore((state) => state._hasHydrated);
  const isRefreshing = useAuthStore((state) => state.isRefreshing);
  const isAuthenticated = useIsAuthenticated();

  const initialCode = useRef(formatDeviceCode(searchParams.get('code') ?? peekDevicePending() ?? '')).current;
  const [code, setCode] = useState(initialCode);
  const [step, setStep] = useState<Step>('code');
  const [request, setRequest] = useState<DeviceRequest | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const settled = hasHydrated && !isRefreshing;

  // The saved code has done its job once the page holds it.
  useEffect(() => {
    if (settled && isAuthenticated) clearDevicePending();
  }, [settled, isAuthenticated]);

  // Signed out: keep the code for after the login.
  useEffect(() => {
    if (settled && !isAuthenticated && isCompleteDeviceCode(initialCode)) saveDevicePending(initialCode);
  }, [settled, isAuthenticated, initialCode]);

  const fail = (e: unknown) => setError(t(`device.errors.${errorKey(e)}`));

  const check = async () => {
    setError('');
    setBusy(true);
    try {
      setRequest(await deviceApi.lookup(code));
      setStep('details');
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  };

  const decide = async (approve: boolean) => {
    setError('');
    setBusy(true);
    try {
      if (approve) await deviceApi.approve(code);
      else await deviceApi.deny(code);
      setStep(approve ? 'approved' : 'denied');
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  };

  if (!settled) {
    return (
      <Shell>
        <div role="status" className="flex justify-center text-text-secondary">
          <Spinner />
        </div>
      </Shell>
    );
  }

  if (!isAuthenticated) {
    return (
      <Shell>
        <div className="space-y-6 text-center">
          <div className="mx-auto flex size-20 items-center justify-center rounded-full bg-primary/10 text-primary-text">
            <Terminal className="h-8 w-8" />
          </div>
          <div>
            <h1 className="mb-2 text-2xl font-bold text-text-primary">{t('device.loginRequiredTitle')}</h1>
            <p className="text-text-secondary">{t('device.loginRequiredBody')}</p>
          </div>
          <div className="flex flex-col gap-3 sm:flex-row">
            <Button variant="ghost" className="flex-1" onClick={() => navigate('/auth/register')}>
              {t('device.createAccount')}
            </Button>
            <Button variant="primary" className="flex-1" onClick={() => navigate('/auth/login')}>
              {t('device.logIn')}
            </Button>
          </div>
        </div>
      </Shell>
    );
  }

  if (step === 'approved' || step === 'denied') {
    const approved = step === 'approved';
    return (
      <Shell>
        <div className="space-y-6 text-center">
          <div
            className={`mx-auto flex size-20 items-center justify-center rounded-full ${approved ? 'bg-success/10 text-success' : 'bg-error/10 text-error'}`}
          >
            {approved ? <CheckCircle2 className="h-8 w-8" /> : <XCircle className="h-8 w-8" />}
          </div>
          <div>
            <h1 className="mb-2 text-2xl font-bold text-text-primary">
              {approved ? t('device.approvedTitle') : t('device.deniedTitle')}
            </h1>
            <p className="text-text-secondary">{approved ? t('device.approvedBody') : t('device.deniedBody')}</p>
          </div>
          <Button variant="ghost" fullWidth onClick={() => navigate('/')}>
            {t('device.goHome')}
          </Button>
        </div>
      </Shell>
    );
  }

  const minutes = request ? Math.max(0, Math.floor((Date.now() - new Date(request.createdAt).getTime()) / 60000)) : 0;

  return (
    <Shell>
      <div className="space-y-2 text-center">
        <div className="mx-auto flex size-14 items-center justify-center rounded-lg bg-primary text-primary-fg">
          <Terminal className="h-7 w-7" />
        </div>
        <h1 className="text-lg font-bold text-text-primary">{t('device.title')}</h1>
        <p className="text-text-secondary">{t('device.subtitle')}</p>
      </div>

      {step === 'code' && (
        <form
          className="flex flex-col gap-4 rounded-lg border border-border bg-surface p-5"
          onSubmit={(e) => {
            e.preventDefault();
            if (isCompleteDeviceCode(code)) void check();
          }}
        >
          <div className="flex flex-col gap-2">
            <label className="font-sans text-sm text-text-secondary" htmlFor="device-code">
              {t('device.codeLabel')}
            </label>
            <Input
              id="device-code"
              className="text-center font-mono text-lg uppercase tracking-widest"
              autoComplete="off"
              autoCapitalize="characters"
              spellCheck={false}
              placeholder="XXXX-XXXX"
              value={code}
              onChange={(e) => setCode(formatDeviceCode(e.target.value))}
            />
          </div>
          {error && (
            <p role="alert" className="flex items-start gap-2 text-sm text-error">
              <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
              {error}
            </p>
          )}
          <Button type="submit" variant="primary" fullWidth isLoading={busy} disabled={!isCompleteDeviceCode(code)}>
            {t('device.check')}
          </Button>
        </form>
      )}

      {step === 'details' && request && (
        <div className="overflow-hidden rounded-lg border border-border bg-surface">
          <div className="flex flex-col gap-2 px-6 py-4">
            <Row label={t('device.code')} value={code} />
            <Row label={t('device.client')} value={request.client} mono={false} />
            <Row label={t('device.program')} value={formatUserAgent(request.userAgent, t('device.unknown'))} mono={false} />
            <Row label={t('device.requestIp')} value={request.ip || t('device.unknown')} />
            <Row label={t('device.viewerIp')} value={request.viewerIp || t('device.unknown')} />
            <Row
              label={t('device.requested')}
              value={minutes < 1 ? t('device.justNow') : t('device.minutesAgo', { count: minutes })}
              mono={false}
            />
          </div>
          <div className="flex gap-2 border-t border-border bg-warning/10 px-6 py-3.5 text-warning">
            <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0" />
            <p role="note" className="text-sm">
              {t('device.warning')}
            </p>
          </div>
          {error && (
            <p role="alert" className="flex items-start gap-2 border-t border-border px-6 py-3.5 text-sm text-error">
              <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
              {error}
            </p>
          )}
          <div className="flex justify-end gap-2 border-t border-border px-6 py-3.5">
            <Button variant="ghost" onClick={() => void decide(false)} disabled={busy}>
              {t('device.deny')}
            </Button>
            <Button variant="primary" onClick={() => void decide(true)} isLoading={busy}>
              {t('device.approve')}
            </Button>
          </div>
        </div>
      )}
    </Shell>
  );
};
