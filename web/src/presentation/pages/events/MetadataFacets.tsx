import { ChevronDown, ChevronRight } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { MetadataFieldType, MetadataFilters, TriggerEvent } from '@/domain/entities/Event';
import { Skeleton } from '@/presentation/components/ui';
import {
  computeFieldCoverage,
  computeFieldFacets,
  computeNumericRange,
} from './eventsExplorerModel';

interface MetadataFacetsProps {
  fields: Record<string, MetadataFieldType>;
  totalEventsAnalyzed: number;
  source: string;
  events: TriggerEvent[];
  activeFilters: MetadataFilters;
  isLoading: boolean;
  onToggleValue: (field: string, value: unknown) => void;
}

const TYPE_TEXT: Record<MetadataFieldType, string> = {
  string: 'text-text-secondary',
  number: 'text-success',
  boolean: 'text-warning',
  object: 'text-primary',
  array: 'text-primary',
  null: 'text-text-muted',
};

const DEFAULT_OPEN_FIELDS = 4;

export const MetadataFacets: React.FC<MetadataFacetsProps> = ({
  fields,
  totalEventsAnalyzed,
  source,
  events,
  activeFilters,
  isLoading,
  onToggleValue,
}) => {
  const { t } = useTranslation('events');
  const [openFields, setOpenFields] = useState<Record<string, boolean>>({});
  const fieldKeys = Object.keys(fields).sort((left, right) => left.localeCompare(right));

  const isOpen = (key: string, index: number) => openFields[key] ?? index < DEFAULT_OPEN_FIELDS;

  const toggleField = (key: string, index: number) => {
    setOpenFields((previous) => ({ ...previous, [key]: !isOpen(key, index) }));
  };

  const isActive = (field: string, value: unknown) =>
    field in activeFilters && String(activeFilters[field]) === String(value);

  return (
    <aside
      aria-label={t('schema.title')}
      className="border-border bg-surface flex w-full flex-none flex-col gap-3 rounded-lg border p-3 lg:sticky lg:top-4 lg:max-h-[calc(100vh-6rem)] lg:w-[216px] lg:overflow-y-auto"
    >
      <div className="flex flex-col gap-0.5">
        <h2 className="text-text-muted text-xs font-medium tracking-widest uppercase">
          {t('schema.title')}
        </h2>
        <p className="text-text-secondary text-xs">
          {t('schema.analyzed', { count: totalEventsAnalyzed })}
        </p>
        <p className="text-text-muted font-mono text-xs break-words">{source}</p>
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
        <p className="text-text-muted text-xs">{t('schema.empty')}</p>
      ) : (
        fieldKeys.map((key, index) => {
          const type = fields[key];
          const expanded = isOpen(key, index);
          const panelId = `metadata-field-${key.replace(/[^a-zA-Z0-9_-]/g, '-')}`;
          const facets = type === 'number' ? [] : computeFieldFacets(events, key);
          const range = type === 'number' ? computeNumericRange(events, key) : null;
          const coverage = computeFieldCoverage(events, key);

          return (
            <div key={key} className="flex flex-col gap-1.5">
              <button
                type="button"
                onClick={() => toggleField(key, index)}
                aria-expanded={expanded}
                aria-controls={expanded ? panelId : undefined}
                className="focus-visible:ring-primary flex items-center gap-1.5 rounded text-left outline-none focus-visible:ring-2"
              >
                {expanded ? (
                  <ChevronDown className="text-text-muted size-3 shrink-0" />
                ) : (
                  <ChevronRight className="text-text-muted size-3 shrink-0" />
                )}
                <span className="text-primary min-w-0 flex-1 truncate font-mono text-xs font-medium">
                  {key}
                </span>
                <span
                  className={`border-border rounded border px-1.5 font-mono text-xs font-medium ${TYPE_TEXT[type]}`}
                >
                  {t(`schema.types.${type}`)}
                </span>
              </button>

              <div
                title={t('schema.coverage', { percent: coverage })}
                className="flex items-center gap-1.5"
              >
                <div className="bg-border h-[3px] flex-1 rounded-full">
                  <div
                    className="bg-primary h-full rounded-full"
                    style={{ width: `${coverage}%` }}
                  />
                </div>
                <span className="text-text-muted shrink-0 text-right font-mono text-xs">
                  {t('schema.coverageValue', { percent: coverage })}
                </span>
              </div>

              {expanded && (
                <div id={panelId} className="flex flex-col gap-0.5 pl-4">
                  {type === 'number' ? (
                    range ? (
                      <span className="text-text-secondary font-mono text-xs">
                        {t('schema.range', { min: range.min, max: range.max })}
                      </span>
                    ) : (
                      <span className="text-text-muted text-xs">{t('schema.notPresent')}</span>
                    )
                  ) : facets.length === 0 ? (
                    <span className="text-text-muted text-xs">{t('schema.notPresent')}</span>
                  ) : (
                    facets.map((facet) => {
                      const active = isActive(key, facet.value);
                      return (
                        <button
                          key={facet.label}
                          type="button"
                          onClick={() => onToggleValue(key, facet.value)}
                          aria-pressed={active}
                          title={facet.label}
                          className={`focus-visible:ring-primary flex items-center justify-between gap-2 rounded px-1.5 py-0.5 text-left font-mono text-xs transition-colors outline-none focus-visible:ring-2 ${
                            active
                              ? 'bg-primary/15 text-primary'
                              : 'text-text-secondary hover:bg-surface-hover'
                          }`}
                        >
                          <span className="min-w-0 truncate">{facet.label}</span>
                          <span className="text-text-muted">{facet.count}</span>
                        </button>
                      );
                    })
                  )}
                </div>
              )}
            </div>
          );
        })
      )}
    </aside>
  );
};
