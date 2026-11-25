import { BookOpen, Braces, ExternalLink, Home, Rocket } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useNavigate } from 'react-router-dom';
import { API_SECTIONS } from '@/shared/constants/docsNavigation';
import { docsUrl } from '@/shared/constants/project';

interface DocsSidebarProps {
  className?: string;
  onNavigate?: () => void;
}

const itemClass = (active: boolean): string =>
  `flex w-full items-center gap-2.5 rounded-md px-2.5 py-1.5 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary ${
    active
      ? 'bg-primary/15 text-primary-text'
      : 'text-text-secondary hover:bg-surface-hover hover:text-text-primary'
  }`;

const sectionTitleClass = 'px-2.5 pt-3.5 pb-1.5 text-xs font-medium uppercase tracking-widest text-text-secondary';

export const DocsSidebar: React.FC<DocsSidebarProps> = ({ className = '', onNavigate }) => {
  const { t, i18n } = useTranslation('docs');
  const navigate = useNavigate();
  const location = useLocation();

  const go = (path: string) => {
    navigate(path);
    onNavigate?.();
  };

  const isActive = (path: string) =>
    location.pathname === path || location.pathname.startsWith(`${path}/`);

  return (
    <nav aria-label={t('sidebar.label')} className={`flex w-full flex-col gap-1 ${className}`}>
      <button
        type="button"
        onClick={() => go('/docs')}
        className={itemClass(location.pathname === '/docs')}
      >
        <Home className="size-4" />
        {t('sidebar.overview')}
      </button>

      <div>
        <p className={sectionTitleClass}>{t('sidebar.guides')}</p>
        <a
          href={docsUrl(i18n.language, '/guides/getting-started/')}
          target="_blank"
          rel="noopener noreferrer"
          onClick={onNavigate}
          className={itemClass(false)}
        >
          <Rocket className="size-4" />
          {t('sidebar.guidesLink')}
          <ExternalLink className="ml-auto size-3.5" aria-hidden="true" />
        </a>
      </div>

      <div>
        <p className={sectionTitleClass}>{t('sidebar.apiReference')}</p>
        <div className="flex flex-col gap-0.5">
          <button
            type="button"
            onClick={() => go('/docs/api-overview')}
            className={itemClass(isActive('/docs/api-overview'))}
          >
            <BookOpen className="size-4" />
            {t('sidebar.apiOverview')}
          </button>
          {API_SECTIONS.map((section) => (
            <button
              key={section.tag}
              type="button"
              onClick={() => go(`/docs/api/${encodeURIComponent(section.tag)}`)}
              className={itemClass(isActive(`/docs/api/${encodeURIComponent(section.tag)}`))}
            >
              <span className="[&>svg]:size-4">{section.icon}</span>
              {t(`sidebar.apiSections.${section.tag}`, section.title)}
            </button>
          ))}
        </div>
      </div>

      <div>
        <button
          type="button"
          onClick={() => go('/docs/schemas')}
          className={itemClass(isActive('/docs/schemas'))}
        >
          <Braces className="size-4" />
          {t('sidebar.schemas')}
        </button>
      </div>
    </nav>
  );
};
