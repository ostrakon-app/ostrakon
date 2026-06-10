import { ChevronDown, ChevronUp } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useLocation } from 'react-router-dom';
import { SETTINGS_NAVIGATION } from '@/shared/constants/settingsNavigation';

interface SettingsSidebarProps {
  className?: string;
  onNavigate?: () => void;
}

export const SettingsSidebar: React.FC<SettingsSidebarProps> = ({ className = '', onNavigate }) => {
  const { t } = useTranslation('settings');
  const navigate = useNavigate();
  const location = useLocation();
  const [expandedSections, setExpandedSections] = useState<Set<string>>(
    new Set(SETTINGS_NAVIGATION.map(s => s.id))
  );

  const toggleSection = (section: string) => {
    const newExpanded = new Set(expandedSections);
    if (newExpanded.has(section)) {
      newExpanded.delete(section);
    } else {
      newExpanded.add(section);
    }
    setExpandedSections(newExpanded);
  };

  const handleNavigation = (path: string) => {
    navigate(`/settings/${path}`);
    onNavigate?.();
  };

  const isActive = (path: string) => {
    return location.pathname === `/settings/${path}` || location.pathname.startsWith(`/settings/${path}/`);
  };

  return (
    <nav className={`w-64 flex-shrink-0 overflow-y-auto ${className}`}>
      <div className="p-4 space-y-4">
        {/* Header */}
        <div className="px-3 py-2">
          <h2 className="text-lg font-bold text-text-primary">{t('sidebar.title')}</h2>
          <p className="text-xs text-text-muted">{t('sidebar.subtitle')}</p>
        </div>

        {/* Navigation Sections */}
        {SETTINGS_NAVIGATION.map((section) => (
          <div key={section.id}>
            <button
              onClick={() => toggleSection(section.id)}
              className={`w-full flex items-center justify-between px-3 py-2 text-xs font-semibold uppercase tracking-wider hover:text-text-secondary ${
                section.id === 'danger' ? 'text-error' : 'text-text-muted'
              }`}
            >
              <span>{t(section.titleKey)}</span>
              {expandedSections.has(section.id)
                ? <ChevronUp className="w-4 h-4" />
                : <ChevronDown className="w-4 h-4" />
              }
            </button>

            {expandedSections.has(section.id) && (
              <div className="mt-1 space-y-1">
                {section.items.map((item) => (
                  <button
                    key={item.path}
                    onClick={() => handleNavigation(item.path)}
                    className={`w-full flex items-center gap-2 px-3 py-2 rounded-md text-sm transition-colors ${
                      isActive(item.path)
                        ? 'bg-primary/20 text-primary'
                        : section.id === 'danger'
                        ? 'text-error hover:text-error/80 hover:bg-error/10'
                        : 'text-text-secondary hover:text-text-primary hover:bg-surface-hover'
                    }`}
                  >
                    {item.icon}
                    {t(item.titleKey)}
                  </button>
                ))}
              </div>
            )}
          </div>
        ))}
      </div>
    </nav>
  );
};
