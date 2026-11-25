import React from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useLocation } from 'react-router-dom';
import { usePlansEnabled } from '@/presentation/hooks/usePlansEnabled';
import { PLAN_SETTINGS_PATH, SETTINGS_NAVIGATION } from '@/shared/constants/settingsNavigation';

interface SettingsSidebarProps {
  className?: string;
  onNavigate?: () => void;
}

export const SettingsSidebar: React.FC<SettingsSidebarProps> = ({ className = '', onNavigate }) => {
  const { t } = useTranslation('settings');
  const navigate = useNavigate();
  const location = useLocation();
  const { plansEnabled } = usePlansEnabled();

  const handleNavigation = (path: string) => {
    navigate(`/settings/${path}`);
    onNavigate?.();
  };

  const isActive = (path: string) => {
    return location.pathname === `/settings/${path}` || location.pathname.startsWith(`/settings/${path}/`);
  };

  return (
    <nav className={`flex w-full flex-col gap-0.5 ${className}`}>
      {SETTINGS_NAVIGATION.map((section) => {
        const isDanger = section.id === 'danger';
        return (
          <div key={section.id}>
            <div
              className={`px-2.5 pt-3.5 pb-1.5 text-xs font-medium uppercase tracking-widest ${
                isDanger ? 'text-error' : 'text-text-secondary'
              }`}
            >
              {t(section.titleKey)}
            </div>
            <div className="flex flex-col gap-0.5">
              {section.items
                .filter((item) => plansEnabled || item.path !== PLAN_SETTINGS_PATH)
                .map((item) => (
                <button
                  key={item.path}
                  type="button"
                  onClick={() => handleNavigation(item.path)}
                  className={`flex w-full items-center gap-2.5 rounded-md px-2.5 py-1.5 text-sm font-medium transition-colors ${
                    isActive(item.path)
                      ? 'bg-primary/15 text-primary-text'
                      : isDanger
                      ? 'text-error hover:bg-error/10'
                      : 'text-text-secondary hover:bg-surface-hover hover:text-text-primary'
                  }`}
                >
                  {item.icon}
                  {t(item.titleKey)}
                </button>
                ))}
            </div>
          </div>
        );
      })}
    </nav>
  );
};
