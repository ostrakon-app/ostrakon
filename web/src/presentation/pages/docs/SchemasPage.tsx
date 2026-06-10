import { AlertCircle, Search, Braces, Zap, Activity, Building2, KeyRound, ChevronUp, ChevronDown, SearchX } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { SchemaViewer } from '@/presentation/components/features/docs';
import { Spinner } from '@/presentation/components/ui';
import { loadOpenAPISpec, type ParsedSpec, type ParsedSchema } from '@/shared/utils/openApiParser';

type SchemaEntry = [string, ParsedSchema];

export const SchemasPage: React.FC = () => {
  const { t } = useTranslation('docs');
  const [spec, setSpec] = useState<ParsedSpec | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');
  const [expandedSchemas, setExpandedSchemas] = useState<Set<string>>(new Set());

  useEffect(() => {
    loadOpenAPISpec()
      .then(setSpec)
      .catch((err) => setError(err.message))
      .finally(() => setLoading(false));
  }, []);

  const toggleSchema = (name: string) => {
    const newExpanded = new Set(expandedSchemas);
    if (newExpanded.has(name)) {
      newExpanded.delete(name);
    } else {
      newExpanded.add(name);
    }
    setExpandedSchemas(newExpanded);
  };

  if (loading) {
    return (
      <div className="flex items-center justify-center h-64">
        <Spinner size="lg" />
      </div>
    );
  }

  if (error || !spec) {
    return (
      <div className="text-center py-12">
        <AlertCircle className="w-8 h-8 text-error mb-4" />
        <h2 className="text-xl font-semibold text-text-primary mb-2">{t('schema.errorLoading')}</h2>
        <p className="text-text-secondary">{error}</p>
      </div>
    );
  }

  const schemas: SchemaEntry[] = Array.from(spec.schemas.entries());
  const filteredSchemas = schemas.filter(([name]) =>
    name.toLowerCase().includes(searchQuery.toLowerCase())
  );

  // Group schemas by category
  const groupedSchemas = groupSchemasByCategory(filteredSchemas, t);

  return (
    <div className="space-y-6">
      {/* Sticky Header with Search */}
      <div className="sticky top-0 z-10 bg-background/95 backdrop-blur-sm -mx-6 px-6 py-4 -mt-6 border-b border-border space-y-4">
        <div>
          <h1 className="text-2xl font-bold text-text-primary mb-1">{t('schema.title')}</h1>
          <p className="text-text-secondary text-sm">
            {t('schema.subtitle')}
          </p>
        </div>

        {/* Search */}
        <div className="relative">
          <Search className="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-text-muted" />
          <input
            type="text"
            placeholder="{t('schema.searchPlaceholder')}"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="w-full pl-10 pr-4 py-2 bg-surface border border-border rounded-lg text-text-primary placeholder-text-muted focus:outline-none focus:border-primary/50"
          />
        </div>

        {/* Stats */}
        <div className="flex items-center gap-4 text-sm text-text-muted">
          <span>{t('schema.totalSchemas', { count: schemas.length })}</span>
          {searchQuery && <span>• {t('schema.matching', { count: filteredSchemas.length })}</span>}
        </div>
      </div>

      {/* Schema Groups */}
      <div className="space-y-8">
        {Object.entries(groupedSchemas).map(([category, categorySchemas]) => (
          <div key={category}>
            <h2 className="text-lg font-semibold text-text-primary mb-4 flex items-center gap-2">
              {getCategoryIcon(category)}
              {category}
              <span className="text-sm font-normal text-text-muted">
                ({categorySchemas.length})
              </span>
            </h2>

            <div className="space-y-3">
              {categorySchemas.map(([name, schema]) => (
                <div
                  key={name}
                  className="rounded-lg border border-border bg-surface overflow-hidden"
                >
                  <button
                    onClick={() => toggleSchema(name)}
                    className="w-full flex items-center justify-between p-4 text-left hover:bg-surface-hover transition-colors"
                  >
                    <div className="flex items-center gap-3">
                      <span className="font-mono text-sm text-primary">{name}</span>
                      <span className="text-xs px-1.5 py-0.5 rounded bg-surface-hover text-text-secondary">
                        {t('schema.properties', { count: schema.properties.length })}
                      </span>
                    </div>
                    {expandedSchemas.has(name) ? <ChevronUp className="w-4 h-4 text-text-muted" /> : <ChevronDown className="w-4 h-4 text-text-muted" />}
                  </button>

                  {expandedSchemas.has(name) && (
                    <div className="border-t border-border p-4">
                      <SchemaViewer schema={schema} schemas={spec.schemas} />
                    </div>
                  )}
                </div>
              ))}
            </div>
          </div>
        ))}
      </div>

      {filteredSchemas.length === 0 && (
        <div className="text-center py-12">
          <SearchX className="w-8 h-8 text-text-muted mb-4" />
          <p className="text-text-secondary">{t('schema.noMatch', { query: searchQuery })}</p>
        </div>
      )}
    </div>
  );
};

function groupSchemasByCategory(schemas: SchemaEntry[], t: (key: string) => string): Record<string, SchemaEntry[]> {
  const catAuth = t('schema.categories.authentication');
  const catTriggers = t('schema.categories.triggers');
  const catEvents = t('schema.categories.events');
  const catTenants = t('schema.categories.tenants');
  const catApiKeys = t('schema.categories.apiKeys');
  const catOther = t('schema.categories.other');

  const groups: Record<string, SchemaEntry[]> = {
    [catAuth]: [],
    [catTriggers]: [],
    [catEvents]: [],
    [catTenants]: [],
    [catApiKeys]: [],
    [catOther]: [],
  };

  for (const entry of schemas) {
    const [name] = entry;
    const lowerName = name.toLowerCase();

    if (lowerName.includes('login') || lowerName.includes('auth') || lowerName.includes('account') || lowerName.includes('logout') || lowerName.includes('register') || lowerName.includes('refresh') || lowerName.includes('rotate')) {
      groups[catAuth].push(entry);
    } else if (lowerName.includes('trigger') || lowerName.includes('access')) {
      groups[catTriggers].push(entry);
    } else if (lowerName.includes('event') || lowerName.includes('stats') || lowerName.includes('bucket')) {
      groups[catEvents].push(entry);
    } else if (lowerName.includes('tenant') || lowerName.includes('member') || lowerName.includes('invitation')) {
      groups[catTenants].push(entry);
    } else if (lowerName.includes('key') || lowerName.includes('apikey')) {
      groups[catApiKeys].push(entry);
    } else {
      groups[catOther].push(entry);
    }
  }

  // Remove empty groups
  return Object.fromEntries(
    Object.entries(groups).filter(([, items]) => items.length > 0)
  );
}

function getCategoryIcon(category: string): React.ReactNode {
  const icons: Record<string, React.ReactNode> = {
    'Authentication': <KeyRound className="w-4 h-4 text-text-muted" />,
    'Triggers': <Zap className="w-4 h-4 text-text-muted" />,
    'Events': <Activity className="w-4 h-4 text-text-muted" />,
    'Tenants': <Building2 className="w-4 h-4 text-text-muted" />,
    'API Keys': <KeyRound className="w-4 h-4 text-text-muted" />,
    'Other': <Braces className="w-4 h-4 text-text-muted" />,
  };
  return icons[category] || <Braces className="w-4 h-4 text-text-muted" />;
}
