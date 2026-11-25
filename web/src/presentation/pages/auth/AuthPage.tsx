import { Eye, EyeOff, Copy, AlertTriangle, Info, X } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'react-router-dom';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { useLoginViewModel } from '../../viewModels/useLoginViewModel';
import { useRegisterViewModel } from '../../viewModels/useRegisterViewModel';

export interface AuthPageProps {
  mode?: 'login' | 'register';
}

export const AuthPage: React.FC<AuthPageProps> = ({ mode: initialMode = 'login' }) => {
  const { t } = useTranslation('common');
  const [activeMode, setActiveMode] = useState<'login' | 'register'>(initialMode);

  const {
    osp: loginOsp,
    setOsp: setLoginOsp,
    error: loginError,
    handleLogin,
    goToLanding,
    isLoading: isLoginLoading,
    canSubmit,
  } = useLoginViewModel();

  const {
    osp: generatedOsp,
    error: registerError,
    handleGenerate,
    copyOsp,
    isLoading: isRegisterLoading,
    hasOsp,
  } = useRegisterViewModel();

  const [showPassword, setShowPassword] = useState(false);

  // Purely informative: only the exact value set by the account deletion flow counts.
  const [searchParams] = useSearchParams();
  const [noticeDismissed, setNoticeDismissed] = useState(false);
  const showDeletedNotice = searchParams.get('deleted') === '1' && !noticeDismissed;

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
          {/* Tab toggle */}
          <div className="bg-surface-elevated rounded-md p-1 flex gap-1">
            <button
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
                handleLogin();
              }}
              className="flex flex-col gap-4"
            >
              <input type="hidden" name="username" autoComplete="username" value="ostrakon-user" />

              <div className="flex flex-col gap-2">
                <label
                  className="text-text-secondary text-sm font-sans"
                  htmlFor="osp-login"
                >
                  {t('auth.ospLabel')}
                </label>
                <div className="relative">
                  <Input
                    id="osp-login"
                    name="password"
                    type={showPassword ? 'text' : 'password'}
                    autoComplete="current-password"
                    placeholder={t('auth.ospPlaceholder')}
                    value={loginOsp}
                    onChange={(e) => setLoginOsp(e.target.value)}
                    className="text-center font-mono pr-10"
                  />
                  <button
                    type="button"
                    onClick={() => setShowPassword(!showPassword)}
                    className="absolute right-3 top-1/2 -translate-y-1/2 text-text-secondary hover:text-text-primary transition-colors"
                    aria-label={showPassword ? 'Hide password' : 'Show password'}
                  >
                    {showPassword ? (
                      <EyeOff className="w-4 h-4" />
                    ) : (
                      <Eye className="w-4 h-4" />
                    )}
                  </button>
                </div>
              </div>

              {loginError && (
                <p className="text-error text-sm text-center font-sans">{loginError}</p>
              )}

              <Button
                type="submit"
                disabled={!canSubmit || isLoginLoading}
                className="w-full h-11 font-semibold"
              >
                {isLoginLoading ? t('auth.signingIn') : t('auth.signIn')}
              </Button>
            </form>
          )}

          {/* Register mode */}
          {activeMode === 'register' && (
            <div className="flex flex-col gap-4">
              {!hasOsp ? (
                <div className="flex flex-col gap-4 py-2">
                  <p className="text-text-secondary text-sm font-sans text-center">
                    {t('auth.generate.description')}
                  </p>
                  {registerError && (
                    <p className="text-error text-sm text-center font-sans">{registerError}</p>
                  )}
                  <Button
                    onClick={handleGenerate}
                    disabled={isRegisterLoading}
                    className="w-full h-11 font-semibold"
                  >
                    {isRegisterLoading ? t('auth.generate.generating') : t('auth.generate.button')}
                  </Button>
                </div>
              ) : (
                <>
                  <div className="flex flex-col gap-2 rounded-md bg-background p-4 border border-border">
                    <p className="text-text-secondary text-xs uppercase tracking-wide font-sans">
                      {t('auth.generate.yourOsp')}
                    </p>
                    <div className="flex items-center justify-between gap-2">
                      <p className="text-text-primary text-lg font-mono tracking-widest leading-normal flex-grow break-all select-all">
                        {generatedOsp}
                      </p>
                      <button
                        onClick={copyOsp}
                        className="text-text-secondary hover:text-text-primary transition-colors p-1 shrink-0"
                        aria-label={t("a11y.copyOsp")}
                      >
                        <Copy className="w-4 h-4" />
                      </button>
                    </div>
                  </div>

                  <div className="flex items-start gap-3 rounded-md bg-warning/10 p-4 border border-warning/20">
                    <AlertTriangle className="w-4 h-4 text-warning shrink-0 mt-0.5" />
                    <p className="text-warning/80 text-sm font-sans leading-relaxed">
                      {t('auth.generate.saveWarning')}
                    </p>
                  </div>

                  <Button
                    onClick={() => setActiveMode('login')}
                    className="w-full h-11 font-semibold"
                  >
                    {t('auth.generate.savedButton')}
                  </Button>
                </>
              )}
            </div>
          )}
        </div>

        {/* Back to landing */}
        <p className="text-center text-text-secondary text-sm font-sans">
          <button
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
