import { ExternalLink } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { useParams } from 'react-router-dom';
import { docsUrl } from '@/shared/constants/project';

// Former in-app guide route (#/docs/guides/<slug>): the guides now live on the docs site.
export const GuideMovedPage: React.FC = () => {
  const { slug = '' } = useParams<{ slug: string }>();
  const { t, i18n } = useTranslation('docs');
  const href = docsUrl(i18n.language, `/guides/${encodeURIComponent(slug)}/`);

  return (
    <div className="flex flex-col items-center gap-3 rounded-lg border border-border bg-surface px-5 py-11 text-center">
      <h1 className="text-lg font-semibold text-text-primary">{t('moved.title')}</h1>
      <p className="max-w-md text-sm text-text-secondary">{t('moved.description')}</p>
      <a
        href={href}
        target="_blank"
        rel="noopener noreferrer"
        className="inline-flex items-center gap-1.5 text-sm font-medium text-primary-text hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
      >
        {t('moved.link')}
        <ExternalLink className="size-3.5" aria-hidden="true" />
      </a>
    </div>
  );
};
