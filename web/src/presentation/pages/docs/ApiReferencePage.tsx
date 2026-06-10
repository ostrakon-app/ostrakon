import { AlertCircle, SearchX } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams, useNavigate } from 'react-router-dom';
import { EndpointCard } from '@/presentation/components/features/docs';
import { Spinner } from '@/presentation/components/ui';
import { API_SECTIONS } from '@/shared/constants/docsNavigation';
import { loadOpenAPISpec, type ParsedSpec, type ParsedEndpoint } from '@/shared/utils/openApiParser';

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
      <div className="flex items-center justify-center h-64">
        <Spinner size="lg" />
      </div>
    );
  }

  if (error) {
    return (
      <div className="text-center py-12">
        <AlertCircle className="w-8 h-8 text-error mb-4" />
        <h2 className="text-xl font-semibold text-text-primary mb-2">{t('api.errorLoading')}</h2>
        <p className="text-text-secondary">{error}</p>
      </div>
    );
  }

  if (!spec || !tag) {
    return (
      <div className="text-center py-12">
        <h2 className="text-xl font-semibold text-text-primary">{t('api.selectSection')}</h2>
      </div>
    );
  }

  const decodedTag = decodeURIComponent(tag);
  const endpoints = spec.endpointsByTag.get(decodedTag) || [];
  const section = API_SECTIONS.find((s) => s.tag === decodedTag);

  if (endpoints.length === 0) {
    return (
      <div className="text-center py-12">
        <SearchX className="w-8 h-8 text-text-muted mb-4" />
        <h2 className="text-xl font-semibold text-text-primary mb-2">{t('api.noEndpoints.title')}</h2>
        <p className="text-text-secondary">{t('api.noEndpoints.description', { tag: decodedTag })}</p>
        <button
          onClick={() => navigate('/docs')}
          className="mt-4 text-primary hover:underline"
        >
          {t('api.noEndpoints.backLink')}
        </button>
      </div>
    );
  }

  // Group endpoints by path prefix for better organization
  const groupedEndpoints = groupEndpointsByPath(endpoints);

  return (
    <div className="space-y-6">
      {/* Sticky Header */}
      <div className="sticky top-0 z-10 bg-background/95 backdrop-blur-sm -mx-6 px-6 py-4 -mt-6 border-b border-border">
        <div className="flex items-center gap-3 mb-1">
          {section && (
            <span className="text-primary">
              {section.icon}
            </span>
          )}
          <h1 className="text-2xl font-bold text-text-primary">
            {section?.title || decodedTag}
          </h1>
          <span className="text-sm px-2 py-0.5 rounded bg-surface-hover text-text-secondary">
            {t('api.endpointCount', { count: endpoints.length })}
          </span>
        </div>
        <p className="text-text-secondary text-sm">
          {t(`api.tagDescriptions.${decodedTag}`, { defaultValue: t('api.endpointsFor', { tag: decodedTag }) })}
        </p>
      </div>

      {/* Endpoints */}
      <div className="space-y-4">
        {Object.entries(groupedEndpoints).map(([group, groupEndpoints]) => (
          <div key={group}>
            {Object.keys(groupedEndpoints).length > 1 && (
              <h2 className="text-sm font-medium text-text-muted uppercase tracking-wider mb-3">
                {group}
              </h2>
            )}
            <div className="space-y-3">
              {groupEndpoints.map((endpoint) => (
                <EndpointCard
                  key={endpoint.id}
                  endpoint={endpoint}
                  schemas={spec.schemas}
                  basePath={spec.basePath}
                />
              ))}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
};

function groupEndpointsByPath(endpoints: ParsedEndpoint[]): Record<string, ParsedEndpoint[]> {
  const groups: Record<string, ParsedEndpoint[]> = {};

  for (const endpoint of endpoints) {
    // Extract the first two path segments as the group
    const pathParts = endpoint.path.split('/').filter(Boolean);
    const group = pathParts.slice(0, 2).join('/');

    if (!groups[group]) {
      groups[group] = [];
    }
    groups[group].push(endpoint);
  }

  return groups;
}
