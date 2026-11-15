import { ArrowLeft, ArrowRight } from 'lucide-react';
import React, { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router-dom';
import { MarkdownRenderer } from '@/presentation/components/features/docs';
import { NotFound } from '@/presentation/components/ui';
import { GUIDES, type GuideItem } from '@/shared/constants/docsNavigation';
import { getApiOverviewMarkdown, getGuideMarkdown } from '@/shared/utils/docsContent';
import { useBreadcrumbStore } from '../../stores/breadcrumbStore';

type DocKind = 'guide' | 'api';

interface DocPageProps {
  kind?: DocKind;
}

export const DocPage: React.FC<DocPageProps> = ({ kind = 'guide' }) => {
  const { slug } = useParams<{ slug: string }>();
  const navigate = useNavigate();
  const { t } = useTranslation('docs');
  const setBreadcrumbs = useBreadcrumbStore((state) => state.setItems);

  const entry = kind === 'api' ? null : GUIDES.find((item) => item.slug === slug);
  const content =
    kind === 'api'
      ? getApiOverviewMarkdown()
      : slug
        ? getGuideMarkdown(slug)
        : null;

  useEffect(() => {
    if (kind === 'api') {
      setBreadcrumbs([
        { label: t('guide.breadcrumb.docs'), path: '/docs' },
        { label: t('guide.breadcrumb.api') },
      ]);
      return;
    }

    if (!slug || !entry) return;

    setBreadcrumbs([
      { label: t('guide.breadcrumb.docs'), path: '/docs' },
      { label: t('guide.breadcrumb.guides') },
      { label: t(`sidebar.guidesList.${entry.slug}`, entry.title) },
    ]);
  }, [kind, slug, entry, setBreadcrumbs, t]);

  if (!content) {
    return (
      <NotFound
        title={t('guide.notFound.title')}
        description={t('guide.notFound.description', { slug: slug ?? '' })}
        onBack={() => navigate('/docs')}
        backLabel={t('guide.notFound.backLink')}
      />
    );
  }

  return (
    <div className="flex flex-col gap-8">
      <article className="min-w-0">
        <MarkdownRenderer content={content} />
      </article>

      {kind === 'guide' && slug && (
        <nav className="border-t border-border pt-4">
          <GuideNavigation currentSlug={slug} />
        </nav>
      )}
    </div>
  );
};

const GuideNavigation: React.FC<{ currentSlug: string }> = ({ currentSlug }) => {
  const navigate = useNavigate();
  const { t } = useTranslation('docs');
  const currentIndex = GUIDES.findIndex((guide) => guide.slug === currentSlug);
  const prevGuide = currentIndex > 0 ? GUIDES[currentIndex - 1] : null;
  const nextGuide = currentIndex >= 0 && currentIndex < GUIDES.length - 1 ? GUIDES[currentIndex + 1] : null;

  const label = (guide: GuideItem) => t(`sidebar.guidesList.${guide.slug}`, guide.title);

  const linkClass =
    'flex items-center gap-2 rounded-lg border border-border px-3 py-2 text-sm text-text-secondary transition-colors hover:border-border-strong hover:text-text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary';

  return (
    <div className="flex items-center justify-between gap-4">
      {prevGuide ? (
        <button
          type="button"
          onClick={() => navigate(`/docs/guides/${prevGuide.slug}`)}
          className={linkClass}
        >
          <ArrowLeft className="size-4" />
          <span>{label(prevGuide)}</span>
        </button>
      ) : (
        <div />
      )}

      {nextGuide ? (
        <button
          type="button"
          onClick={() => navigate(`/docs/guides/${nextGuide.slug}`)}
          className={linkClass}
        >
          <span>{label(nextGuide)}</span>
          <ArrowRight className="size-4" />
        </button>
      ) : (
        <div />
      )}
    </div>
  );
};
