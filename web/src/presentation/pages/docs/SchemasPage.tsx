import { Activity, Braces, Building2, ChevronDown, ChevronUp, KeyRound, Search, SearchX, Zap } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { SchemaViewer } from '@/presentation/components/features/docs';
import { Badge, ErrorState, Skeleton } from '@/presentation/components/ui';
import { loadOpenAPISpec, type ParsedSchema, type ParsedSpec } from '@/shared/utils/openApiParser';

type SchemaEntry = [string, ParsedSchema];
type CategoryKey = 'authentication' | 'triggers' | 'events' | 'tenants' | 'apiKeys' | 'other';

const CATEGORY_ORDER: CategoryKey[] = ['authentication', 'triggers', 'events', 'tenants', 'apiKeys', 'other'];

const categorize = (name: string): CategoryKey => {
  const lower = name.toLowerCase();

  if (
    lower.includes('login') ||
    lower.includes('auth') ||
    lower.includes('account') ||
    lower.includes('logout') ||
    lower.includes('register') ||
    lower.includes('refresh') ||
    lower.includes('rotate')
  ) {
    return 'authentication';
  }
  if (lower.includes('trigger') || lower.includes('access')) return 'triggers';
  if (lower.includes('event') || lower.includes('stats') || lower.includes('bucket')) return 'events';
  if (lower.includes('tenant') || lower.includes('member') || lower.includes('invitation')) return 'tenants';
  if (lower.includes('key') || lower.includes('apikey')) return 'apiKeys';
  return 'other';
};

const categoryIcon = (category: CategoryKey): React.ReactNode => {
  const icons: Record<CategoryKey, React.ReactNode> = {
    authentication: <KeyRound className="size-4 text-text-secondary" />,
    triggers: <Zap className="size-4 text-text-secondary" />,
    events: <Activity className="size-4 text-text-secondary" />,
    tenants: <Building2 className="size-4 text-text-secondary" />,
    apiKeys: <KeyRound className="size-4 text-text-secondary" />,
    other: <Braces className="size-4 text-text-secondary" />,
  };
  return icons[category];
};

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
    setExpandedSchemas((current) => {
      const next = new Set(current);
      if (next.has(name)) {
        next.delete(name);
      } else {
        next.add(name);
      }
      return next;
    });
  };

  if (loading) {
    return (
      <div className="flex flex-col gap-3" aria-busy="true">
        <Skeleton className="h-7 w-40" />
        <Skeleton className="h-4 w-72" />
        <Skeleton className="h-10 w-full rounded-md" />
        {Array.from({ length: 4 }).map((_, index) => (
          <Skeleton key={index} className="h-12 w-full rounded-md" />
        ))}
      </div>
    );
  }

  if (error || !spec) {
    return <ErrorState title={t('schema.errorLoading')} description={error ?? undefined} />;
  }

  const schemas: SchemaEntry[] = Array.from(spec.schemas.entries());
  const filteredSchemas = schemas.filter(([name]) =>
    name.toLowerCase().includes(searchQuery.toLowerCase())
  );

  const groupedSchemas: Record<CategoryKey, SchemaEntry[]> = {
    authentication: [],
    triggers: [],
    events: [],
    tenants: [],
    apiKeys: [],
    other: [],
  };

  for (const entry of filteredSchemas) {
    groupedSchemas[categorize(entry[0])].push(entry);
  }

  const visibleGroups = CATEGORY_ORDER.filter((category) => groupedSchemas[category].length > 0);

  return (
    <div className="flex flex-col gap-5">
      <header className="flex flex-col gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-text-primary">{t('schema.title')}</h1>
          <p className="text-text-secondary">{t('schema.subtitle')}</p>
        </div>

        <div className="relative">
          <Search className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-text-secondary" />
          <input
            type="search"
            aria-label={t('schema.searchPlaceholder')}
            placeholder={t('schema.searchPlaceholder')}
            value={searchQuery}
            onChange={(event) => setSearchQuery(event.target.value)}
            className="w-full rounded-md border border-border bg-background py-2 pl-9 pr-3 text-sm text-text-primary placeholder:text-text-secondary focus:border-primary focus:outline-none focus-visible:ring-2 focus-visible:ring-primary"
          />
        </div>

        <p className="text-xs text-text-secondary">
          {t('schema.totalSchemas', { count: schemas.length })}
          {searchQuery && ` · ${t('schema.matching', { count: filteredSchemas.length })}`}
        </p>
      </header>

      {visibleGroups.map((category) => (
        <section key={category} className="flex flex-col gap-2">
          <h2 className="flex items-center gap-2 text-base font-semibold text-text-primary">
            {categoryIcon(category)}
            {t(`schema.categories.${category}`)}
            <span className="text-xs font-normal text-text-secondary">
              ({groupedSchemas[category].length})
            </span>
          </h2>

          <div className="flex flex-col gap-2">
            {groupedSchemas[category].map(([name, schema]) => {
              const expanded = expandedSchemas.has(name);
              return (
                <div key={name} className="overflow-hidden rounded-lg border border-border bg-surface">
                  <button
                    type="button"
                    onClick={() => toggleSchema(name)}
                    aria-expanded={expanded}
                    className="flex w-full items-center justify-between gap-3 px-3 py-2.5 text-left transition-colors hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                  >
                    <span className="flex min-w-0 items-center gap-3">
                      <span className="truncate font-mono text-sm text-primary-text">{name}</span>
                      <Badge>{t('schema.properties', { count: schema.properties.length })}</Badge>
                    </span>
                    {expanded ? (
                      <ChevronUp className="size-4 shrink-0 text-text-secondary" />
                    ) : (
                      <ChevronDown className="size-4 shrink-0 text-text-secondary" />
                    )}
                  </button>

                  {expanded && (
                    <div className="border-t border-border bg-background p-3">
                      <SchemaViewer schema={schema} schemas={spec.schemas} />
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        </section>
      ))}

      {filteredSchemas.length === 0 && (
        <div className="flex flex-col items-center gap-2 py-12 text-center">
          <SearchX className="size-8 text-text-secondary" />
          <p className="text-text-secondary">{t('schema.noMatch', { query: searchQuery })}</p>
        </div>
      )}
    </div>
  );
};
