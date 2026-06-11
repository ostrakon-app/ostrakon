import { LayoutDashboard, Compass, BookOpen, Hash, Settings, Plus, Sun, Moon } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useNavigate } from 'react-router-dom';
import { useAuthStore } from '../../stores/authStore';
import { useCreateTriggerModalStore } from '../../stores/createTriggerModalStore';
import { useThemeStore } from '../../stores/themeStore';
import { Breadcrumbs } from '../ui/Breadcrumbs';

interface AppShellProps {
  children: React.ReactNode;
}

const NAV_ITEMS = [
  { labelKey: 'nav.dashboard', path: '/dashboard', exact: true, icon: <LayoutDashboard className="w-4 h-4" /> },
  { labelKey: 'nav.explore', path: '/explore', exact: true, icon: <Compass className="w-4 h-4" /> },
  { labelKey: 'nav.docs', path: '/docs', exact: false, icon: <BookOpen className="w-4 h-4" /> },
];

export const AppShell: React.FC<AppShellProps> = ({ children }) => {
  const location = useLocation();
  const navigate = useNavigate();
  const { t } = useTranslation('common');
  const account = useAuthStore((state) => state.account);
  const themeId = useThemeStore((state) => state.themeId);
  const setTheme = useThemeStore((state) => state.setTheme);
  const openCreateTrigger = useCreateTriggerModalStore((state) => state.open);

  const isActive = (item: { path: string; exact?: boolean }) =>
    item.exact ? location.pathname === item.path : location.pathname.startsWith(item.path);

  const toggleTheme = () => setTheme(themeId === 'dark' ? 'light' : 'dark');
  const accountInitial = account?.id?.slice(0, 2).toUpperCase() ?? 'BC';

  return (
    <div className="flex h-screen bg-background overflow-hidden">
      <aside className="w-60 flex-shrink-0 border-r border-border bg-surface flex flex-col">
        <div
          role="button"
          tabIndex={0}
          onClick={() => navigate('/dashboard')}
          onKeyDown={(e) => e.key === 'Enter' && navigate('/dashboard')}
          className="h-14 flex items-center px-4 border-b border-border cursor-pointer gap-2 hover:opacity-80 transition-opacity outline-none"
        >
          <div className="w-7 h-7 rounded-lg bg-gradient-to-br from-primary to-purple-500 flex items-center justify-center shrink-0">
            <Hash className="w-4 h-4 text-text-primary" />
          </div>
          <span className="font-bold text-text-primary text-lg">{t('brand')}</span>
        </div>

        <nav className="flex-1 px-3 py-4 space-y-1 overflow-y-auto">
          {NAV_ITEMS.map((item) => {
            const active = isActive(item);
            return (
              <button
                key={item.path}
                onClick={() => navigate(item.path)}
                className={`w-full flex items-center gap-3 rounded-lg px-3 py-2 text-sm transition-colors text-left ${
                  active
                    ? 'bg-primary/10 text-primary font-medium'
                    : 'text-text-secondary hover:text-text-primary hover:bg-surface-hover'
                }`}
              >
                <span className={active ? 'text-primary' : 'text-text-muted'}>
                  {item.icon}
                </span>
                {t(item.labelKey)}
              </button>
            );
          })}
        </nav>

        <div className="p-3 border-t border-border flex items-center gap-2">
          <div className="w-7 h-7 rounded-full bg-surface-hover border border-border flex items-center justify-center text-xs font-bold text-text-primary shrink-0">
            {accountInitial}
          </div>
          <span className="flex-1 text-text-secondary text-xs truncate font-mono">
            {account?.plan ?? 'free'}
          </span>
          <button
            onClick={() => navigate('/settings')}
            aria-label={t("a11y.settings")}
            className="text-text-muted hover:text-text-primary transition-colors p-1 rounded"
          >
            <Settings className="w-4 h-4" />
          </button>
        </div>
      </aside>

      <div className="flex-1 flex flex-col overflow-hidden">
        <header className="h-14 border-b border-border flex items-center px-6 justify-between shrink-0 bg-surface">
          <Breadcrumbs />
          <div className="flex items-center gap-2">
            <button
              onClick={openCreateTrigger}
              className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-primary hover:bg-primary/90 text-text-primary text-sm font-medium transition-colors"
            >
              <Plus className="w-4 h-4" />
              {t('appShell.newTrigger')}
            </button>
            <button
              onClick={toggleTheme}
              aria-label={t("a11y.toggleTheme")}
              className="p-2 rounded-lg text-text-muted hover:text-text-primary hover:bg-surface-hover transition-colors"
            >
              {themeId === 'dark' ? <Sun className="w-4 h-4" /> : <Moon className="w-4 h-4" />}
            </button>
          </div>
        </header>
        <main className="flex-1 overflow-y-auto p-6">{children}</main>
      </div>
    </div>
  );
};
