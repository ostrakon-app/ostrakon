import { Download, X } from 'lucide-react';
import React, { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { MetadataFilters } from '@/domain/entities/Event';
import { Button } from '@/presentation/components/ui';
import { useGroupTriggers } from '@/presentation/hooks/useGroups';
import {
  buildEventsCsv,
  computeTableFields,
} from '@/presentation/pages/events/eventsExplorerModel';
import { EventsTable } from '@/presentation/pages/events/EventsTable';
import { MetadataFacets } from '@/presentation/pages/events/MetadataFacets';
import { useEventsExplorer } from '@/presentation/pages/events/useEventsExplorer';
import { TIME_RANGE_TO_FROM } from '@/shared/constants/config';
import { resolveChartColor } from '@/shared/utils/chartColor';

const EVENTS_RANGE = '24h' as const;

interface GroupEventsTabProps {
  groupId: string;
  groupName: string;
}

/** The group's event explorer: the shared explorer scoped to the group triggers. */
export const GroupEventsTab: React.FC<GroupEventsTabProps> = ({ groupId, groupName }) => {
  const { t } = useTranslation(['triggers', 'events']);
  const [jsonText, setJsonText] = useState('');
  const [jsonFilter, setJsonFilter] = useState<MetadataFilters | null>(null);
  const [jsonError, setJsonError] = useState<string | null>(null);
  const [facetFilters, setFacetFilters] = useState<MetadataFilters>({});

  const combinedFilter = useMemo<MetadataFilters>(
    () => ({ ...(jsonFilter ?? {}), ...facetFilters }),
    [jsonFilter, facetFilters],
  );

  const groupScope = useMemo(() => ({ groupId }), [groupId]);
  const {
    events,
    schema,
    isLoadingEvents,
    isFetchingNextPage,
    isPlaceholderData,
    hasMore,
    loadMore,
    eventsError,
    refetchEvents,
    skippedTriggerIds,
    truncated,
  } = useEventsExplorer(groupScope, { timeRange: EVENTS_RANGE, filter: combinedFilter });

  // Names and colors only: the events themselves come from one group-scoped request.
  const { data: groupTriggers, isLoading: isLoadingTriggers } = useGroupTriggers(groupId);
  const triggers = useMemo(
    () => (groupTriggers ?? []).filter((trigger) => trigger.groupId === groupId),
    [groupTriggers, groupId],
  );
  const isLoading = isLoadingTriggers || isLoadingEvents;

  const triggerNames = useMemo(
    () => Object.fromEntries(triggers.map((trigger) => [trigger.id, trigger.name])),
    [triggers],
  );
  const triggerColors = useMemo(
    () =>
      Object.fromEntries(
        triggers.map((trigger) => [trigger.id, resolveChartColor(trigger.color).cssVar]),
      ),
    [triggers],
  );

  const tableFields = useMemo(() => {
    const schemaKeys = Object.keys(schema.fields).sort((left, right) => left.localeCompare(right));
    return computeTableFields(schemaKeys, events);
  }, [schema.fields, events]);

  const handleToggleFacet = (field: string, value: unknown) => {
    if (value === null || value === undefined || typeof value === 'object') return;
    setFacetFilters((previous) => {
      const next = { ...previous };
      if (field in next && String(next[field]) === String(value)) {
        delete next[field];
      } else {
        next[field] = value as string | number | boolean;
      }
      return next;
    });
  };

  const handleApplyJson = () => {
    const trimmed = jsonText.trim();
    if (!trimmed) {
      setJsonFilter(null);
      setJsonError(null);
      return;
    }

    try {
      const parsed: unknown = JSON.parse(trimmed);
      if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) {
        setJsonError(t('events:filters.invalidJson'));
        return;
      }
      setJsonFilter(parsed as MetadataFilters);
      setJsonError(null);
    } catch {
      setJsonError(t('events:filters.invalidJson'));
    }
  };

  const handleClearJson = () => {
    setJsonText('');
    setJsonFilter(null);
    setJsonError(null);
  };

  const handleExport = () => {
    if (events.length === 0) {
      toast.error(t('events:export.empty'));
      return;
    }

    // TODO(BEC-93): swap for the server-side CSV endpoint when it lands.
    const csv = buildEventsCsv(events, triggerNames);
    const blob = new Blob([csv], { type: 'text/csv;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement('a');
    anchor.href = url;
    anchor.download = `events-${new Date().toISOString().replace(/[:.]/g, '-')}.csv`;
    anchor.click();
    URL.revokeObjectURL(url);
    toast.success(t('events:export.success', { count: events.length }));
  };

  const chips: Array<{ key: string; label: string; onRemove: () => void }> = [];
  for (const [field, value] of Object.entries(jsonFilter ?? {})) {
    chips.push({
      key: `json-${field}`,
      label: t('events:filters.chipFilter', { key: field, value: String(value) }),
      onRemove: () =>
        setJsonFilter((previous) => {
          if (!previous) return previous;
          const next = { ...previous };
          delete next[field];
          return next;
        }),
    });
  }
  for (const [field, value] of Object.entries(facetFilters)) {
    chips.push({
      key: `facet-${field}`,
      label: t('events:filters.chipFilter', { key: field, value: String(value) }),
      onRemove: () =>
        setFacetFilters((previous) => {
          const next = { ...previous };
          delete next[field];
          return next;
        }),
    });
  }

  const filterLabel = Object.keys(combinedFilter).length > 0 ? JSON.stringify(combinedFilter) : '—';

  return (
    <div className="flex flex-col gap-4">
      <header className="flex flex-wrap items-center gap-2.5">
        {chips.map((chip) => (
          <span
            key={chip.key}
            className="border-primary/40 bg-primary/10 text-primary-text inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 font-mono text-xs"
          >
            {chip.label}
            <button
              type="button"
              onClick={chip.onRemove}
              aria-label={t('events:filters.removeChip', { label: chip.label })}
              className="hover:bg-primary/20 focus-visible:ring-primary rounded-full p-0.5 transition-colors outline-none focus-visible:ring-2"
            >
              <X className="size-3" />
            </button>
          </span>
        ))}
        <div className="flex-1" />
        <span className="text-text-secondary font-mono text-xs" aria-live="polite">
          {t('events:loaded', { count: events.length })}
        </span>
        <Button
          variant="outline"
          icon={<Download className="size-4" />}
          onClick={handleExport}
          className="px-3 py-1.5 text-xs"
        >
          {t('events:export.label')}
        </Button>
      </header>

      <section className="flex flex-col gap-1.5">
        <div className="flex flex-wrap items-center gap-2">
          <div
            className={`bg-background flex min-w-[260px] flex-1 items-center overflow-hidden rounded-md border ${
              jsonError ? 'border-error' : 'border-border'
            }`}
          >
            <label
              htmlFor="group-events-json-filter"
              className="border-border text-text-secondary border-r px-2.5 py-1.5 font-mono text-xs"
            >
              {t('events:filters.jsonLabel')}
            </label>
            <input
              id="group-events-json-filter"
              value={jsonText}
              onChange={(event) => setJsonText(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === 'Enter') handleApplyJson();
              }}
              placeholder={t('events:filters.jsonPlaceholder')}
              spellCheck={false}
              aria-invalid={jsonError !== null}
              aria-describedby={jsonError ? 'group-events-json-error' : undefined}
              className="text-text-primary placeholder:text-text-secondary focus-visible:ring-primary min-w-0 flex-1 bg-transparent px-2.5 py-1.5 font-mono text-xs outline-none focus-visible:ring-2"
            />
          </div>

          <Button variant="secondary" onClick={handleApplyJson} className="px-3 py-1.5 text-xs">
            {t('events:filters.apply')}
          </Button>
          {(jsonFilter || jsonText) && (
            <Button variant="ghost" onClick={handleClearJson} className="px-2 py-1.5 text-xs">
              {t('events:filters.clear')}
            </Button>
          )}
        </div>
        {jsonError && (
          <p id="group-events-json-error" className="text-error text-xs">
            {jsonError}
          </p>
        )}
        <div className="text-text-secondary flex flex-wrap items-center justify-between gap-2.5 font-mono text-xs">
          <span className="min-w-[240px] flex-1 break-words">
            {t('events:filters.request', {
              scope: groupName,
              range: EVENTS_RANGE,
              filter: filterLabel,
            })}
          </span>
          <span className="shrink-0">{t('events:filters.reserved')}</span>
        </div>
      </section>

      {skippedTriggerIds.length > 0 && (
        <div
          role="status"
          className="border-warning/40 bg-warning/10 text-warning rounded-md border px-3 py-2 text-xs"
        >
          {t('events:errors.partial', { count: skippedTriggerIds.length })}
        </div>
      )}
      {truncated && <p className="text-text-secondary text-xs">{t('events:errors.truncated')}</p>}

      <div className="flex flex-col items-start gap-3 lg:flex-row">
        <MetadataFacets
          fields={schema.fields}
          totalEventsAnalyzed={schema.totalEventsAnalyzed}
          source={t('groups.details.events.schemaSource', { id: groupId })}
          scope={groupScope}
          from={TIME_RANGE_TO_FROM[EVENTS_RANGE]}
          activeFilters={combinedFilter}
          isLoading={isLoading}
          onToggleValue={handleToggleFacet}
        />
        <EventsTable
          events={events}
          fields={tableFields}
          triggerNames={triggerNames}
          triggerColors={triggerColors}
          nextCursor={null}
          isLoading={isLoading}
          isFetchingNextPage={isFetchingNextPage}
          isPlaceholderData={isPlaceholderData}
          hasMore={hasMore}
          error={eventsError}
          onLoadMore={loadMore}
          onRetry={refetchEvents}
        />
      </div>
    </div>
  );
};
