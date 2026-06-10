import { FileText, ChevronRight, ArrowLeft, ArrowRight } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams, useNavigate } from 'react-router-dom';
import { MarkdownRenderer } from '@/presentation/components/features/docs';
import { Spinner } from '@/presentation/components/ui';
import { GUIDES } from '@/shared/constants/docsNavigation';

export const GuidePage: React.FC = () => {
  const { slug } = useParams<{ slug: string }>();
  const navigate = useNavigate();
  const { t } = useTranslation('docs');
  const [content, setContent] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const guide = GUIDES.find((g) => g.slug === slug);

  useEffect(() => {
    if (!slug) return;

    setLoading(true);
    setError(null);

    fetch(`/docs/guides/${slug}.md`)
      .then((res) => {
        if (!res.ok) {
          throw new Error(`Guide not found: ${slug}`);
        }
        return res.text();
      })
      .then(setContent)
      .catch((err) => setError(err.message))
      .finally(() => setLoading(false));
  }, [slug]);

  if (loading) {
    return (
      <div className="flex items-center justify-center h-64">
        <Spinner size="lg" />
      </div>
    );
  }

  if (error || !content) {
    return (
      <div className="text-center py-12">
        <FileText className="w-8 h-8 text-text-muted mb-4" />
        <h2 className="text-xl font-semibold text-text-primary mb-2">
          {t('guide.notFound.title')}
        </h2>
        <p className="text-text-secondary mb-4">
          {t('guide.notFound.description', { slug })}
        </p>
        <button
          onClick={() => navigate('/docs')}
          className="text-primary hover:underline"
        >
          {t('guide.notFound.backLink')}
        </button>
      </div>
    );
  }

  return (
    <div>
      {/* Sticky Header */}
      <div className="sticky top-0 z-10 bg-background/95 backdrop-blur-sm -mx-6 px-6 py-4 mb-4 border-b border-border">
        {/* Breadcrumb */}
        <nav className="flex items-center gap-2 text-sm text-text-muted">
          <button
            onClick={() => navigate('/docs')}
            className="hover:text-text-secondary transition-colors"
          >
            {t('guide.breadcrumb.docs')}
          </button>
          <ChevronRight className="w-4 h-4" />
          <span>{t('guide.breadcrumb.guides')}</span>
          <ChevronRight className="w-4 h-4" />
          <span className="text-text-secondary">{guide?.title || slug}</span>
        </nav>
      </div>

      {/* Content */}
      <article className="prose prose-invert max-w-none">
        <MarkdownRenderer content={content} />
      </article>

      {/* Navigation */}
      <div className="mt-12 pt-6 border-t border-border">
        <GuideNavigation currentSlug={slug!} />
      </div>
    </div>
  );
};

const GuideNavigation: React.FC<{ currentSlug: string }> = ({ currentSlug }) => {
  const navigate = useNavigate();
  const currentIndex = GUIDES.findIndex((g) => g.slug === currentSlug);
  const prevGuide = currentIndex > 0 ? GUIDES[currentIndex - 1] : null;
  const nextGuide = currentIndex < GUIDES.length - 1 ? GUIDES[currentIndex + 1] : null;

  return (
    <div className="flex items-center justify-between">
      {prevGuide ? (
        <button
          onClick={() => navigate(`/docs/guides/${prevGuide.slug}`)}
          className="flex items-center gap-2 text-text-secondary hover:text-text-primary transition-colors"
        >
          <ArrowLeft className="w-5 h-5" />
          <span>{prevGuide.title}</span>
        </button>
      ) : (
        <div />
      )}

      {nextGuide ? (
        <button
          onClick={() => navigate(`/docs/guides/${nextGuide.slug}`)}
          className="flex items-center gap-2 text-text-secondary hover:text-text-primary transition-colors"
        >
          <span>{nextGuide.title}</span>
          <ArrowRight className="w-5 h-5" />
        </button>
      ) : (
        <div />
      )}
    </div>
  );
};
