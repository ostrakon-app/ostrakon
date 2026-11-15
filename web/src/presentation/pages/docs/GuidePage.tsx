import { ArrowLeft, ArrowRight } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router-dom';
import { MarkdownRenderer } from '@/presentation/components/features/docs';
import { NotFound, Spinner } from '@/presentation/components/ui';
import { GUIDES } from '@/shared/constants/docsNavigation';
import { useBreadcrumbStore } from '../../stores/breadcrumbStore';

interface GuideResult {
  slug: string | null;
  content: string | null;
  error: string | null;
}

export const GuidePage: React.FC = () => {
  const { slug } = useParams<{ slug: string }>();
  const navigate = useNavigate();
  const { t } = useTranslation('docs');
  const [result, setResult] = useState<GuideResult>({ slug: null, content: null, error: null });

  const guide = GUIDES.find((entry) => entry.slug === slug);
  const setBreadcrumbs = useBreadcrumbStore((state) => state.setItems);

  useEffect(() => {
    if (slug && guide) {
      setBreadcrumbs([
        { label: t('guide.breadcrumb.docs'), path: '/docs' },
        { label: t('guide.breadcrumb.guides') },
        { label: t(`sidebar.guidesList.${guide.slug}`, guide.title) },
      ]);
    }
  }, [slug, guide, setBreadcrumbs, t]);

  useEffect(() => {
    if (!slug) return;

    let cancelled = false;

    fetch(`/docs/guides/${slug}.md`)
      .then((res) => {
        if (!res.ok) {
          throw new Error(`Guide not found: ${slug}`);
        }
        return res.text();
      })
      .then((text) => {
        if (!cancelled) setResult({ slug, content: text, error: null });
      })
      .catch((err: Error) => {
        if (!cancelled) setResult({ slug, content: null, error: err.message });
      });

    return () => {
      cancelled = true;
    };
  }, [slug]);

  const loading = result.slug !== slug;
  const content = result.slug === slug ? result.content : null;
  const error = result.slug === slug ? result.error : null;

  if (loading) {
    return (
      <div className="flex items-center justify-center py-16">
        <Spinner size="lg" />
      </div>
    );
  }

  if (error || !content) {
    return (
      <NotFound
        title={t('guide.notFound.title')}
        description={t('guide.notFound.description', { slug })}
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

      {slug && (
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
  const nextGuide = currentIndex < GUIDES.length - 1 ? GUIDES[currentIndex + 1] : null;

  const label = (guide: (typeof GUIDES)[number]) =>
    t(`sidebar.guidesList.${guide.slug}`, guide.title);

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
