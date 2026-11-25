import { Sun, Moon } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useLocation } from 'react-router-dom';
import { docsUrl } from '@/shared/constants/project';
import { events, track } from '../../../lib/umami';
import { useThemeStore } from '../../stores/themeStore';
import { Logo } from '../ui/Logo';

interface MarketingShellProps {
  children: React.ReactNode;
}

const NAV_LINKS = [
  { labelKey: 'landing.marketing.features', href: '/#features' },
  { labelKey: 'landing.marketing.pricing', href: '/#pricing' },
] as const;

export const MarketingShell: React.FC<MarketingShellProps> = ({ children }) => {
  const navigate = useNavigate();
  const location = useLocation();
  const { t, i18n } = useTranslation('common');
  const docsHref = docsUrl(i18n.language);
  const themeId = useThemeStore((state) => state.themeId);
  const setTheme = useThemeStore((state) => state.setTheme);
  const toggleTheme = () => setTheme(themeId === 'dark' ? 'light' : 'dark');

  const handleNavClick = (link: { labelKey: string; href: string }) => {
    const hash = link.href.split('#')[1];
    if (hash && location.pathname === '/') {
      document.getElementById(hash)?.scrollIntoView({ behavior: 'smooth' });
    } else {
      navigate(link.href);
    }
  };

  return (
    <div
      className="min-h-screen bg-background flex flex-col"
      style={
        {
          // Shares --spacing with the h-16 header class; h-16 == calc(var(--spacing) * 16).
          '--header-height': 'calc(var(--spacing) * 16)',
          '--header-overlap': 'var(--header-height)',
          // Measured on the MarketingShell footer (border-t + py-8 + one text line).
          '--footer-height': '5.25rem',
        } as React.CSSProperties
      }
    >
      <header className="fixed top-0 left-0 right-0 z-50 h-16 flex items-center px-6 border-b border-border/50 bg-background/80 backdrop-blur-md">
        <div
          role="button"
          tabIndex={0}
          onClick={() => navigate('/')}
          onKeyDown={(e) => e.key === 'Enter' && navigate('/')}
          className="flex items-center gap-2 cursor-pointer mr-8 outline-none"
        >
          <Logo className="size-7 flex-none text-primary" aria-hidden />
          <span className="font-bold text-text-primary text-lg">{t('brand')}</span>
        </div>

        <nav className="hidden md:flex items-center gap-1 flex-1">
          {NAV_LINKS.map((link) => (
            <button
              key={link.labelKey}
              onClick={() => handleNavClick(link)}
              className="px-3 py-1.5 rounded-md text-sm text-text-secondary hover:text-text-primary transition-colors"
            >
              {t(link.labelKey)}
            </button>
          ))}
          <a
            href={docsHref}
            target="_blank"
            rel="noopener noreferrer"
            className="px-3 py-1.5 rounded-md text-sm text-text-secondary hover:text-text-primary transition-colors"
          >
            {t('nav.docs')}
          </a>
        </nav>

        <div className="flex items-center gap-3 ml-auto">
          <button
            onClick={toggleTheme}
            aria-label={t("a11y.toggleTheme")}
            className="p-2 rounded-sm text-text-secondary hover:text-text-primary hover:bg-surface-hover transition-colors"
          >
            {themeId === 'dark' ? <Sun className="w-4 h-4" /> : <Moon className="w-4 h-4" />}
          </button>
          <button
            onClick={() => { track(events.ctaSignIn); navigate('/auth/login'); }}
            className="text-sm text-text-secondary hover:text-text-primary transition-colors"
          >
            {t('landing.marketing.signIn')}
          </button>
          <button
            onClick={() => { track(events.ctaGetStarted); navigate('/auth/generate'); }}
            className="flex items-center gap-1.5 px-4 py-2 rounded-md bg-primary hover:bg-primary/90 text-primary-fg text-sm font-medium transition-colors"
          >
            {t('landing.marketing.getStarted')}
          </button>
        </div>
      </header>

      <main className="flex-1 pt-16">{children}</main>

      <footer className="border-t border-border px-6 py-8 flex flex-col sm:flex-row items-center justify-between gap-4">
        <span className="text-text-secondary text-sm">{t('landing.footer.copyright', { year: new Date().getFullYear() })}</span>
        <div className="flex items-center gap-6">
          <a
            href={docsHref}
            target="_blank"
            rel="noopener noreferrer"
            className="text-text-secondary text-sm hover:text-text-primary transition-colors"
          >
            {t('landing.footer.docs')}
          </a>
          <button
            onClick={() => navigate('/explore')}
            className="text-text-secondary text-sm hover:text-text-primary transition-colors"
          >
            {t('landing.footer.explore')}
          </button>
        </div>
      </footer>
    </div>
  );
};
