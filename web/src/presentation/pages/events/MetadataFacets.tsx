import { ChevronDown, ChevronRight } from 'lucide-react';
import React, { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { MetadataFieldType, MetadataFilters } from '@/domain/entities/Event';
import { EventsScope } from '@/domain/repositories/EventRepository';
import { Skeleton } from '@/presentation/components/ui';
import { facetCoveragePercent } from './eventsExplorerModel';
import { useFieldFacets } from './useFieldFacets';

interface MetadataFacetsProps {
  fields: Record<string, MetadataFieldType>;
  totalEventsAnalyzed: number;
  source: string;
  /** Scope of the facets request; `null` disables it. */
  scope: EventsScope | null;
  /** API `from` value of the explorer range. */
  from: string;
  activeFilters: MetadataFilters;
  isLoading: boolean;
  onToggleValue: (field: string, value: unknown) => void;
}

interface FacetFieldProps {
  fieldKey: string;
  type: MetadataFieldType;
  index: number;
  expanded: boolean;
  scope: EventsScope | null;
  from: string;
  filter?: string;
  activeFilters: MetadataFilters;
  onToggle: (key: string, index: number) => void;
  onToggleValue: (field: string, value: unknown) => void;
}

const TYPE_TEXT: Record<MetadataFieldType, string> = {
  string: 'text-text-secondary',
  number: 'text-success',
  boolean: 'text-warning',
  object: 'text-primary-text',
  array: 'text-primary-text',
  null: 'text-text-secondary',
};

const DEFAULT_OPEN_FIELDS = 4;

const FacetField: React.FC<FacetFieldProps> = ({
  fieldKey,
  type,
  index,
  expanded,
  scope,
  from,
  filter,
  activeFilters,
  onToggle,
  onToggleValue,
}) => {
  const { t } = useTranslation('events');
  const { facets, isLoading, isError, isPartial } = useFieldFacets({
    scope,
    field: fieldKey,
    from,
    filter,
    enabled: expanded,
    withTop: type !== 'number',
  });

  const panelId = `metadata-field-${fieldKey.replace(/[^a-zA-Z0-9_-]/g, '-')}`;
  const coverage = facetCoveragePercent(facets.present, facets.totalEvents);
  const hasRange = facets.min !== null && facets.max !== null;

  // Typed comparison: 1 and "1", true and "true" are different filters.
  const isActive = (value: unknown) =>
    Object.hasOwn(activeFilters, fieldKey) && activeFilters[fieldKey] === value;

  return (
    <div className="flex flex-col gap-1.5">
      <button
        type="button"
        onClick={() => onToggle(fieldKey, index)}
        aria-expanded={expanded}
        aria-controls={expanded ? panelId : undefined}
        className="focus-visible:ring-primary flex items-center gap-1.5 rounded text-left outline-none focus-visible:ring-2"
      >
        {expanded ? (
          <ChevronDown className="text-text-secondary size-3 shrink-0" />
        ) : (
          <ChevronRight className="text-text-secondary size-3 shrink-0" />
        )}
        <span className="text-primary-text min-w-0 flex-1 truncate font-mono text-xs font-medium">
          {fieldKey}
        </span>
        <span
          className={`border-border rounded border px-1.5 font-mono text-xs font-medium ${TYPE_TEXT[type]}`}
        >
          {t(`schema.types.${type}`)}
        </span>
      </button>

      {!expanded ? null : isLoading ? (
        <div role="status" aria-label={t('schema.loadingField', { field: fieldKey })}>
          <Skeleton className="h-2 w-full" />
        </div>
      ) : (
        <>
          <div
            title={t('schema.coverage', { percent: coverage })}
            className="flex items-center gap-1.5"
          >
            <div className="bg-border h-[3px] flex-1 rounded-full">
              <div className="bg-primary h-full rounded-full" style={{ width: `${coverage}%` }} />
            </div>
            <span className="text-text-secondary shrink-0 text-right font-mono text-xs">
              {t('schema.coverageValue', { percent: coverage })}
            </span>
          </div>

          <div id={panelId} className="flex flex-col gap-0.5 pl-4">
            {isPartial && !isError && (
              <span role="status" className="text-warning text-xs">
                {t('schema.partial')}
              </span>
            )}
            {isError ? (
              <span className="text-error text-xs">{t('schema.facetsError')}</span>
            ) : type === 'number' ? (
              hasRange ? (
                <span className="text-text-secondary font-mono text-xs">
                  {t('schema.range', { min: facets.min, max: facets.max })}
                </span>
              ) : (
                <span className="text-text-secondary text-xs">{t('schema.notPresent')}</span>
              )
            ) : facets.top.length === 0 ? (
              <span className="text-text-secondary text-xs">{t('schema.notPresent')}</span>
            ) : (
              facets.top.map((facet) => {
                const active = isActive(facet.value);
                const label = facet.label === '' ? t('schema.emptyValue') : facet.label;
                return (
                  <button
                    key={JSON.stringify(facet.value)}
                    type="button"
                    // The explorers drop empty filter values, so "" cannot be applied.
                    disabled={facet.value === ''}
                    onClick={() => onToggleValue(fieldKey, facet.value)}
                    aria-pressed={active}
                    title={label}
                    className={`focus-visible:ring-primary flex items-center justify-between gap-2 rounded px-1.5 py-0.5 text-left font-mono text-xs transition-colors outline-none focus-visible:ring-2 ${
                      active
                        ? 'bg-primary/15 text-primary-text'
                        : 'text-text-secondary hover:bg-surface-hover'
                    }`}
                  >
                    <span className="min-w-0 truncate">{label}</span>
                    <span className="text-text-secondary">{facet.count}</span>
                  </button>
                );
              })
            )}
          </div>
        </>
      )}
    </div>
  );
};

export const MetadataFacets: React.FC<MetadataFacetsProps> = ({
  fields,
  totalEventsAnalyzed,
  source,
  scope,
  from,
  activeFilters,
  isLoading,
  onToggleValue,
}) => {
  const { t } = useTranslation('events');
  const [openFields, setOpenFields] = useState<Record<string, boolean>>({});
  const fieldKeys = Object.keys(fields).sort((left, right) => left.localeCompare(right));

  const filter = useMemo(() => {
    const entries = Object.entries(activeFilters).filter(
      ([, value]) => value !== undefined && value !== null && value !== '',
    );
    return entries.length > 0 ? JSON.stringify(Object.fromEntries(entries)) : undefined;
  }, [activeFilters]);

  const isOpen = (key: string, index: number) => openFields[key] ?? index < DEFAULT_OPEN_FIELDS;

  const toggleField = (key: string, index: number) => {
    setOpenFields((previous) => ({ ...previous, [key]: !isOpen(key, index) }));
  };

  return (
    <aside
      aria-label={t('schema.title')}
      className="border-border bg-surface flex w-full flex-none flex-col gap-3 rounded-lg border p-3 lg:sticky lg:top-4 lg:max-h-[calc(100vh-6rem)] lg:w-[216px] lg:overflow-y-auto"
    >
      <div className="flex flex-col gap-0.5">
        <h2 className="text-text-secondary text-xs font-medium tracking-widest uppercase">
          {t('schema.title')}
        </h2>
        <p className="text-text-secondary text-xs">
          {t('schema.analyzed', { count: totalEventsAnalyzed })}
        </p>
        <p className="text-text-secondary font-mono text-xs break-words">{source}</p>
      </div>

      {isLoading ? (
        <div className="flex flex-col gap-3">
          {[0, 1, 2, 3].map((index) => (
            <div key={index} className="flex flex-col gap-1.5">
              <Skeleton className="h-4 w-3/4" />
              <Skeleton className="h-2 w-full" />
            </div>
          ))}
        </div>
      ) : fieldKeys.length === 0 ? (
        <p className="text-text-secondary text-xs">{t('schema.empty')}</p>
      ) : (
        fieldKeys.map((key, index) => (
          <FacetField
            key={key}
            fieldKey={key}
            type={fields[key]}
            index={index}
            expanded={isOpen(key, index)}
            scope={scope}
            from={from}
            filter={filter}
            activeFilters={activeFilters}
            onToggle={toggleField}
            onToggleValue={onToggleValue}
          />
        ))
      )}
    </aside>
  );
};
