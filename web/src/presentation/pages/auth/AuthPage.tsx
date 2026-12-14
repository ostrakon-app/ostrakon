import { Eye, EyeOff, Info, X } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'react-router-dom';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { LOGIN_ERROR_CODES, toMessageKey } from '../../../shared/auth/oidcCodes';
import { useOidcProviders } from '../../hooks/useOidc';
import { useLoginViewModel } from '../../viewModels/useLoginViewModel';
import {
  MIN_PASSWORD_BYTES,
  useRegisterViewModel,
} from '../../viewModels/useRegisterViewModel';

export interface AuthPageProps {
  mode?: 'login' | 'register';
}

export const AuthPage: React.FC<AuthPageProps> = ({ mode: initialMode = 'login' }) => {
  const { t } = useTranslation('common');
  const [activeMode, setActiveMode] = useState<'login' | 'register'>(initialMode);

  const {
    identifier,
    setIdentifier,
    password: loginPassword,
    setPassword: setLoginPassword,
    error: loginError,
    handleLogin,
    goToLanding,
    isLoading: isLoginLoading,
    canSubmit: canLoginSubmit,
  } = useLoginViewModel();

  const {
    username,
    setUsername,
    email,
    setEmail,
    password: registerPassword,
    setPassword: setRegisterPassword,
    confirmPassword,
    setConfirmPassword,
    passwordInvalid,
    passwordMismatch,
    error: registerError,
    handleRegister,
    isLoading: isRegisterLoading,
    canSubmit: canRegisterSubmit,
  } = useRegisterViewModel();

  const [showLoginPassword, setShowLoginPassword] = useState(false);
  const [showRegisterPassword, setShowRegisterPassword] = useState(false);

  // Purely informative: only the exact value set by the account deletion flow counts.
  const [searchParams, setSearchParams] = useSearchParams();
  const [noticeDismissed, setNoticeDismissed] = useState(false);
  const showDeletedNotice = searchParams.get('deleted') === '1' && !noticeDismissed;

  // An OIDC login that failed lands here with ?error=<code>: only whitelisted
  // codes get their own message, the raw value is never shown.
  // Kept in state so the param can be dropped from the URL once read; a later
  // ?error= while mounted replaces it (state adjusted during render, not in an effect).
  const urlErrorCode = searchParams.get('error');
  const [oidcErrorCode, setOidcErrorCode] = useState(urlErrorCode);
  if (urlErrorCode !== null && urlErrorCode !== oidcErrorCode) setOidcErrorCode(urlErrorCode);
  const oidcErrorKey =
    oidcErrorCode !== null ? toMessageKey(oidcErrorCode, LOGIN_ERROR_CODES) : null;

  useEffect(() => {
    if (!searchParams.has('error')) return;
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        next.delete('error');
        return next;
      },
      { replace: true },
    );
  }, [searchParams, setSearchParams]);

  // No provider (or a failed fetch) means the password form alone, as before.
  const { data: providers = [] } = useOidcProviders();

  return (
    <div className="relative flex min-h-screen w-full flex-col items-center justify-center p-4 bg-background">
      {/* Radial glow */}
      <div className="absolute inset-0 bg-[radial-gradient(ellipse_at_center,color-mix(in_srgb,var(--color-primary)_8%,transparent),transparent_70%)] pointer-events-none" />

      <div className="relative z-10 w-full max-w-sm flex flex-col gap-6">
        {/* Logo */}
        <div className="text-center">
          <h1
            className="font-display text-3xl font-bold text-text-primary cursor-pointer hover:text-primary-text transition-colors"
            onClick={goToLanding}
          >
            {t('auth.brand')}
          </h1>
          <p className="text-text-secondary text-sm font-sans mt-1">
            {t('auth.subtitle')}
          </p>
        </div>

        {showDeletedNotice && (
          <div
            role="status"
            className="flex items-start gap-3 rounded-md bg-primary/10 p-4 border border-primary/20"
          >
            <Info className="w-4 h-4 text-primary-text shrink-0 mt-0.5" />
            <p className="flex-grow text-text-primary text-sm font-sans leading-relaxed">
              {t('auth.accountDeleted')}
            </p>
            <button
              type="button"
              onClick={() => setNoticeDismissed(true)}
              className="text-text-secondary hover:text-text-primary transition-colors shrink-0 rounded-sm focus-visible:ring-2 focus-visible:ring-primary"
              aria-label={t('auth.dismissNotice')}
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        )}

        {/* Card */}
        <div className="bg-surface border border-border rounded-lg p-8 w-full flex flex-col gap-6">
          {oidcErrorKey && (
            <p role="alert" className="text-error text-sm text-center font-sans">
              {t(oidcErrorKey)}
            </p>
          )}

          {/* Tab toggle */}
          <div className="bg-surface-elevated rounded-md p-1 flex gap-1">
            <button
              type="button"
              onClick={() => setActiveMode('login')}
              className={`flex-1 py-2 px-3 rounded text-sm font-medium font-sans transition-all ${
                activeMode === 'login'
                  ? 'bg-primary text-primary-fg'
                  : 'text-text-secondary hover:text-text-primary'
              }`}
            >
              {t('auth.signIn')}
            </button>
            <button
              type="button"
              onClick={() => setActiveMode('register')}
              className={`flex-1 py-2 px-3 rounded text-sm font-medium font-sans transition-all ${
                activeMode === 'register'
                  ? 'bg-primary text-primary-fg'
                  : 'text-text-secondary hover:text-text-primary'
              }`}
            >
              {t('auth.createAccount')}
            </button>
          </div>

          {/* Login mode */}
          {activeMode === 'login' && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void handleLogin();
              }}
              className="flex flex-col gap-4"
            >
              <div className="flex flex-col gap-2">
                <label
                  className="text-text-secondary text-sm font-sans"
                  htmlFor="login-identifier"
                >
                  {t('auth.identifierLabel')}
                </label>
                <Input
                  id="login-identifier"
                  name="username"
                  type="text"
                  autoComplete="username"
                  placeholder={t('auth.identifierPlaceholder')}
                  value={identifier}
                  onChange={(e) => setIdentifier(e.target.value)}
                />
              </div>

              <div className="flex flex-col gap-2">
                <label
                  className="text-text-secondary text-sm font-sans"
                  htmlFor="login-password"
                >
                  {t('auth.passwordLabel')}
                </label>
                <div className="relative">
                  <Input
                    id="login-password"
                    name="password"
                    type={showLoginPassword ? 'text' : 'password'}
                    autoComplete="current-password"
                    placeholder={t('auth.passwordPlaceholder')}
                    value={loginPassword}
                    onChange={(e) => setLoginPassword(e.target.value)}
                    className="pr-10"
                  />
                  <button
                    type="button"
                    onClick={() => setShowLoginPassword(!showLoginPassword)}
                    className="absolute right-3 top-1/2 -translate-y-1/2 text-text-secondary hover:text-text-primary transition-colors"
                    aria-label={showLoginPassword ? t('a11y.hidePassword') : t('a11y.showPassword')}
                  >
                    {showLoginPassword ? (
                      <EyeOff className="w-4 h-4" />
                    ) : (
                      <Eye className="w-4 h-4" />
                    )}
                  </button>
                </div>
              </div>

              {loginError && (
                <p role="alert" className="text-error text-sm text-center font-sans">
                  {loginError}
                </p>
              )}

              <Button
                type="submit"
                disabled={!canLoginSubmit || isLoginLoading}
                className="w-full h-11 font-semibold"
              >
                {isLoginLoading ? t('auth.signingIn') : t('auth.signIn')}
              </Button>
            </form>
          )}

          {/* Register mode */}
          {activeMode === 'register' && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void handleRegister();
              }}
              className="flex flex-col gap-4"
            >
              <div className="flex flex-col gap-2">
                <label
                  className="text-text-secondary text-sm font-sans"
                  htmlFor="register-username"
                >
                  {t('auth.usernameLabel')}
                </label>
                <Input
                  id="register-username"
                  name="username"
                  type="text"
                  autoComplete="username"
                  placeholder={t('auth.usernamePlaceholder')}
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                />
                <p className="text-xs text-text-muted font-sans">{t('auth.usernameHint')}</p>
              </div>

              <div className="flex flex-col gap-2">
                <label
                  className="text-text-secondary text-sm font-sans"
                  htmlFor="register-email"
                >
                  {t('auth.emailLabel')}
                </label>
                <Input
                  id="register-email"
                  name="email"
                  type="email"
                  autoComplete="email"
                  placeholder={t('auth.emailPlaceholder')}
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                />
              </div>

              <div className="flex flex-col gap-2">
                <label
                  className="text-text-secondary text-sm font-sans"
                  htmlFor="register-password"
                >
                  {t('auth.passwordLabel')}
                </label>
                <div className="relative">
                  <Input
                    id="register-password"
                    name="password"
                    type={showRegisterPassword ? 'text' : 'password'}
                    autoComplete="new-password"
                    placeholder={t('auth.newPasswordPlaceholder')}
                    value={registerPassword}
                    onChange={(e) => setRegisterPassword(e.target.value)}
                    aria-invalid={passwordInvalid}
                    className="pr-10"
                  />
                  <button
                    type="button"
                    onClick={() => setShowRegisterPassword(!showRegisterPassword)}
                    className="absolute right-3 top-1/2 -translate-y-1/2 text-text-secondary hover:text-text-primary transition-colors"
                    aria-label={
                      showRegisterPassword ? t('a11y.hidePassword') : t('a11y.showPassword')
                    }
                  >
                    {showRegisterPassword ? (
                      <EyeOff className="w-4 h-4" />
                    ) : (
                      <Eye className="w-4 h-4" />
                    )}
                  </button>
                </div>
                <p
                  className={`text-xs font-sans ${passwordInvalid ? 'text-error' : 'text-text-muted'}`}
                >
                  {t('auth.passwordHint', { min: MIN_PASSWORD_BYTES })}
                </p>
              </div>

              <div className="flex flex-col gap-2">
                <label
                  className="text-text-secondary text-sm font-sans"
                  htmlFor="register-confirm-password"
                >
                  {t('auth.confirmPasswordLabel')}
                </label>
                <Input
                  id="register-confirm-password"
                  name="confirm-password"
                  type={showRegisterPassword ? 'text' : 'password'}
                  autoComplete="new-password"
                  placeholder={t('auth.confirmPasswordPlaceholder')}
                  value={confirmPassword}
                  onChange={(e) => setConfirmPassword(e.target.value)}
                  aria-invalid={passwordMismatch}
                />
                {passwordMismatch && (
                  <p role="alert" className="text-xs text-error font-sans">
                    {t('auth.errors.passwordMismatch')}
                  </p>
                )}
              </div>

              {registerError && (
                <p role="alert" className="text-error text-sm text-center font-sans">
                  {registerError}
                </p>
              )}

              <Button
                type="submit"
                disabled={!canRegisterSubmit || isRegisterLoading}
                className="w-full h-11 font-semibold"
              >
                {isRegisterLoading ? t('auth.register.creating') : t('auth.register.button')}
              </Button>
            </form>
          )}

          {providers.length > 0 && (
            <div className="flex flex-col gap-3">
              <div className="flex items-center gap-3 text-text-muted text-xs font-sans">
                <span className="h-px flex-1 bg-border" />
                {t('auth.oidc.divider')}
                <span className="h-px flex-1 bg-border" />
              </div>
              {providers.map((provider) => (
                <a
                  key={provider.id}
                  href={provider.startUrl}
                  className="flex h-11 w-full items-center justify-center rounded-md border border-border bg-surface-elevated text-sm font-semibold text-text-primary transition-colors hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                >
                  {t('auth.oidc.continueWith', { name: provider.name })}
                </a>
              ))}
            </div>
          )}
        </div>

        {/* Back to landing */}
        <p className="text-center text-text-secondary text-sm font-sans">
          <button
            type="button"
            onClick={goToLanding}
            className="hover:text-text-primary transition-colors underline"
          >
            {t('auth.backToHome')}
          </button>
        </p>
      </div>
    </div>
  );
};
