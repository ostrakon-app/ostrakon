import { Home, ChevronUp, ChevronDown, Braces } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useLocation } from 'react-router-dom';
import { GUIDES, API_SECTIONS } from '@/shared/constants/docsNavigation';

interface DocsSidebarProps {
  className?: string;
  onNavigate?: () => void;
}

export const DocsSidebar: React.FC<DocsSidebarProps> = ({ className = '', onNavigate }) => {
  const navigate = useNavigate();
  const location = useLocation();
  const { t } = useTranslation('docs');
  const [expandedSections, setExpandedSections] = useState<Set<string>>(
    new Set(['guides', 'api'])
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
    navigate(path);
    onNavigate?.();
  };

  const isActive = (path: string) => {
    return location.pathname === path || location.pathname.startsWith(path + '/');
  };

  return (
    <nav className={`w-64 flex-shrink-0 overflow-y-auto ${className}`}>
      <div className="p-4 space-y-6">
        {/* Overview link */}
        <button
          onClick={() => handleNavigation('/docs')}
          className={`w-full flex items-center gap-2 px-3 py-2 rounded-md text-sm font-medium transition-colors ${
            location.pathname === '/docs'
              ? 'bg-primary/20 text-primary'
              : 'text-text-secondary hover:text-text-primary hover:bg-surface-hover'
          }`}
        >
          <Home className="w-5 h-5" />
          {t('sidebar.overview')}
        </button>

        {/* Guides Section */}
        <div>
          <button
            onClick={() => toggleSection('guides')}
            className="w-full flex items-center justify-between px-3 py-2 text-xs font-semibold text-text-muted uppercase tracking-wider hover:text-text-secondary"
          >
            <span>{t('sidebar.guides')}</span>
            {expandedSections.has('guides')
              ? <ChevronUp className="w-4 h-4" />
              : <ChevronDown className="w-4 h-4" />
            }
          </button>

          {expandedSections.has('guides') && (
            <div className="mt-1 space-y-1">
              {GUIDES.map((guide) => (
                <button
                  key={guide.slug}
                  onClick={() => handleNavigation(`/docs/guides/${guide.slug}`)}
                  className={`w-full flex items-center gap-2 px-3 py-2 rounded-md text-sm transition-colors ${
                    isActive(`/docs/guides/${guide.slug}`)
                      ? 'bg-primary/20 text-primary'
                      : 'text-text-secondary hover:text-text-primary hover:bg-surface-hover'
                  }`}
                >
                  {guide.icon}
                  {guide.title}
                </button>
              ))}
            </div>
          )}
        </div>

        {/* API Reference Section */}
        <div>
          <button
            onClick={() => toggleSection('api')}
            className="w-full flex items-center justify-between px-3 py-2 text-xs font-semibold text-text-muted uppercase tracking-wider hover:text-text-secondary"
          >
            <span>{t('sidebar.apiReference')}</span>
            {expandedSections.has('api')
              ? <ChevronUp className="w-4 h-4" />
              : <ChevronDown className="w-4 h-4" />
            }
          </button>

          {expandedSections.has('api') && (
            <div className="mt-1 space-y-1">
              {API_SECTIONS.map((section) => (
                <button
                  key={section.tag}
                  onClick={() => handleNavigation(`/docs/api/${encodeURIComponent(section.tag)}`)}
                  className={`w-full flex items-center gap-2 px-3 py-2 rounded-md text-sm transition-colors ${
                    isActive(`/docs/api/${encodeURIComponent(section.tag)}`)
                      ? 'bg-primary/20 text-primary'
                      : 'text-text-secondary hover:text-text-primary hover:bg-surface-hover'
                  }`}
                >
                  {section.icon}
                  {section.title}
                </button>
              ))}
            </div>
          )}
        </div>

        {/* Schemas Section */}
        <div>
          <button
            onClick={() => handleNavigation('/docs/schemas')}
            className={`w-full flex items-center gap-2 px-3 py-2 rounded-md text-sm font-medium transition-colors ${
              isActive('/docs/schemas')
                ? 'bg-primary/20 text-primary'
                : 'text-text-secondary hover:text-text-primary hover:bg-surface-hover'
            }`}
          >
            <Braces className="w-5 h-5" />
            {t('sidebar.schemas')}
          </button>
        </div>
      </div>
    </nav>
  );
};
