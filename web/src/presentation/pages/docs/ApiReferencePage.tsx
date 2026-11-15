import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router-dom';
import { EndpointCard } from '@/presentation/components/features/docs';
import { Badge, ErrorState, NotFound, Skeleton } from '@/presentation/components/ui';
import { API_SECTIONS } from '@/shared/constants/docsNavigation';
import { loadOpenAPISpec, type ParsedSpec } from '@/shared/utils/openApiParser';

export const ApiReferencePage: React.FC = () => {
  const { tag } = useParams<{ tag: string }>();
  const navigate = useNavigate();
  const { t } = useTranslation('docs');
  const [spec, setSpec] = useState<ParsedSpec | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    loadOpenAPISpec()
      .then(setSpec)
      .catch((err) => setError(err.message))
      .finally(() => setLoading(false));
  }, []);

  if (loading) {
    return (
      <div className="flex flex-col gap-3" aria-busy="true">
        <Skeleton className="h-7 w-56" />
        <Skeleton className="h-4 w-80" />
        {Array.from({ length: 5 }).map((_, index) => (
          <Skeleton key={index} className="h-12 w-full rounded-md" />
        ))}
      </div>
    );
  }

  if (error) {
    return <ErrorState title={t('api.errorLoading')} description={error} />;
  }

  if (!spec || !tag) {
    return (
      <NotFound
        title={t('api.selectSection')}
        onBack={() => navigate('/docs')}
        backLabel={t('api.noEndpoints.backLink')}
      />
    );
  }

  // React Router already decodes route params — decoding again throws on a
  // malformed sequence and mangles a tag that legitimately contains a '%'.
  const decodedTag = tag;
  const endpoints = spec.endpointsByTag.get(decodedTag) || [];
  const section = API_SECTIONS.find((entry) => entry.tag === decodedTag);

  if (endpoints.length === 0) {
    return (
      <NotFound
        title={t('api.noEndpoints.title')}
        description={t('api.noEndpoints.description', { tag: decodedTag })}
        onBack={() => navigate('/docs')}
        backLabel={t('api.noEndpoints.backLink')}
      />
    );
  }

  return (
    <div className="flex flex-col gap-3.5">
      <header className="flex flex-col gap-1">
        <div className="flex flex-wrap items-center gap-2.5">
          <h1 className="text-2xl font-bold tracking-tight text-text-primary">
            {section ? t(`sidebar.apiSections.${section.tag}`, section.title) : decodedTag}
          </h1>
          <Badge>{t('api.endpointCount', { count: endpoints.length })}</Badge>
        </div>
        <p className="text-text-secondary">
          {t(`api.tagDescriptions.${decodedTag}`, {
            defaultValue: t('api.endpointsFor', { tag: decodedTag }),
          })}
        </p>
      </header>

      <div className="flex flex-col gap-2">
        {endpoints.map((endpoint) => (
          <EndpointCard
            key={endpoint.id}
            endpoint={endpoint}
            schemas={spec.schemas}
            basePath={spec.basePath}
          />
        ))}
      </div>
    </div>
  );
};
