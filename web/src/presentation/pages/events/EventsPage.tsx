import { Download, X } from 'lucide-react';
import React, { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { toast } from 'sonner';
import { MetadataFilters } from '@/domain/entities/Event';
import { eventRepository } from '@/infrastructure/repositories';
import { EmptyState } from '@/presentation/components/features/EmptyState';
import { Button, ErrorState } from '@/presentation/components/ui';
import { useTriggersUnscoped } from '@/presentation/hooks/useTriggers';
import { useWorkspaceStore } from '@/presentation/stores/workspaceStore';
import { TIME_RANGE_TO_FROM } from '@/shared/constants/config';
import { exportTriggerEventsUseCase } from '@/shared/useCases/events';
import { buildEventsCsv, computeTableFields } from './eventsExplorerModel';
import { resolveEventsScope } from './eventsScope';
import { EventsTable } from './EventsTable';
import { MetadataFacets } from './MetadataFacets';
import { useEventsExplorer } from './useEventsExplorer';

interface FilterChip {
  key: string;
  label: string;
  onRemove: () => void;
}

// The design has no range control on the explorer; the window is fixed and
// spelled out in the request line under the filter.
const EVENTS_TIME_RANGE = '24h' as const;

export const EventsPage: React.FC = () => {
  const { t } = useTranslation('events');
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();

  // Scope comes from the URL so a trigger or group page can link straight to
  // its events. The producer links land in BEC-138 (trigger) and BEC-140 (group).
  const triggerId = searchParams.get('trigger') || null;

  const [jsonText, setJsonText] = useState('');
  const [jsonFilter, setJsonFilter] = useState<MetadataFilters | null>(null);
  const [jsonError, setJsonError] = useState<string | null>(null);
  const [isExporting, setIsExporting] = useState(false);
  const exportTriggerEvents = exportTriggerEventsUseCase(eventRepository);
  const [facetFilters, setFacetFilters] = useState<MetadataFilters>({});

  const combinedFilter = useMemo<MetadataFilters>(
    () => ({ ...(jsonFilter ?? {}), ...facetFilters }),
    [jsonFilter, facetFilters],
  );

  // The events explorer is cross-workspace, so it reads the unscoped trigger
  // list; it only serves names, colors and the single-trigger export.
  const activeWorkspaceId = useWorkspaceStore((state) => state.activeWorkspaceId);
  const triggersQuery = useTriggersUnscoped();
  const triggers = useMemo(() => triggersQuery.data ?? [], [triggersQuery.data]);
  const isLoadingTriggers = triggersQuery.isLoading;
  const triggersError = triggersQuery.error;
  const refetchTriggers = () => void triggersQuery.refetch();

  const scopedTriggers = useMemo(
    () => (triggerId ? triggers.filter((trigger) => trigger.id === triggerId) : triggers),
    [triggers, triggerId],
  );

  // A hand-typed or stale `?trigger=` id matches no accessible trigger: the
  // queries are disabled, so say so instead of showing an empty "no events" table.
  const unknownScope =
    triggerId !== null &&
    !isLoadingTriggers &&
    !triggers.some((trigger) => trigger.id === triggerId);
  const explorerScope =
    triggerId !== null && (isLoadingTriggers || unknownScope)
      ? null
      : resolveEventsScope(triggerId, activeWorkspaceId);

  const {
    events,
    schema,
    nextCursor,
    isLoadingEvents,
    isFetchingNextPage,
    isPlaceholderData,
    hasMore,
    loadMore,
    eventsError,
    refetchEvents,
    skippedTriggerIds,
    truncated,
    isLoadingSchema,
  } = useEventsExplorer(explorerScope, {
    timeRange: EVENTS_TIME_RANGE,
    filter: combinedFilter,
  });

  const triggerNames = useMemo(
    () => Object.fromEntries(triggers.map((trigger) => [trigger.id, trigger.name])),
    [triggers],
  );
  const triggerColors = useMemo(
    () => Object.fromEntries(triggers.map((trigger) => [trigger.id, trigger.strokeColor])),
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
        setJsonError(t('filters.invalidJson'));
        return;
      }
      setJsonFilter(parsed as MetadataFilters);
      setJsonError(null);
    } catch {
      setJsonError(t('filters.invalidJson'));
    }
  };

  const handleClearJson = () => {
    setJsonText('');
    setJsonFilter(null);
    setJsonError(null);
  };

  const handleClearTriggerScope = () => {
    if (!searchParams.has('trigger')) return;
    const next = new URLSearchParams(searchParams);
    next.delete('trigger');
    setSearchParams(next, { replace: true });
  };

  const downloadBlob = (blob: Blob, filename: string) => {
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement('a');
    anchor.href = url;
    anchor.download = filename;
    anchor.click();
    // Revoking synchronously can cancel the download on some browsers.
    setTimeout(() => URL.revokeObjectURL(url), 10_000);
  };

  const handleExport = async () => {
    // The export endpoint is trigger-scoped: a single scoped trigger exports the
    // whole range server-side, whatever the explorer has loaded.
    if (scopedTriggers.length === 1) {
      setIsExporting(true);
      try {
        const filter = Object.keys(combinedFilter).length > 0 ? JSON.stringify(combinedFilter) : undefined;
        const { blob, filename } = await exportTriggerEvents(scopedTriggers[0].id, {
          from: TIME_RANGE_TO_FROM[EVENTS_TIME_RANGE],
          to: 'now',
          filter,
        });
        downloadBlob(blob, filename ?? `events-${new Date().toISOString().replace(/[:.]/g, '-')}.csv`);
        toast.success(t('export.downloaded'));
      } catch {
        toast.error(t('export.error'));
      } finally {
        setIsExporting(false);
      }
      return;
    }

    // Several triggers in scope: fall back to the loaded events.
    if (events.length === 0) {
      toast.error(t('export.empty'));
      return;
    }

    const csv = buildEventsCsv(events, triggerNames);
    downloadBlob(
      new Blob([csv], { type: 'text/csv;charset=utf-8' }),
      `events-${new Date().toISOString().replace(/[:.]/g, '-')}.csv`,
    );
    toast.success(t('export.success', { count: events.length }));
  };

  const chips: FilterChip[] = [];
  if (triggerId) {
    chips.push({
      key: `trigger-${triggerId}`,
      label: t('filters.chipTrigger', { name: triggerNames[triggerId] ?? triggerId }),
      onRemove: handleClearTriggerScope,
    });
  }
  for (const [field, value] of Object.entries(jsonFilter ?? {})) {
    chips.push({
      key: `json-${field}`,
      label: t('filters.chipFilter', { key: field, value: String(value) }),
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
      label: t('filters.chipFilter', { key: field, value: String(value) }),
      onRemove: () =>
        setFacetFilters((previous) => {
          const next = { ...previous };
          delete next[field];
          return next;
        }),
    });
  }

  const scopeLabel = triggerId ? (triggerNames[triggerId] ?? triggerId) : t('filters.allTriggers');
  const filterLabel = Object.keys(combinedFilter).length > 0 ? JSON.stringify(combinedFilter) : '—';
  const schemaSource = t('schema.source', {
    scope: scopedTriggers.length === 1 ? scopedTriggers[0].id : '*',
  });

  const header = (
    <header className="flex flex-wrap items-center gap-2.5">
      <h1 className="text-text-primary mr-1.5 text-2xl font-bold tracking-tight">{t('title')}</h1>
      {chips.map((chip) => (
        <span
          key={chip.key}
          className="border-primary/40 bg-primary/10 text-primary-text inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 font-mono text-xs"
        >
          {chip.label}
          <button
            type="button"
            onClick={chip.onRemove}
            aria-label={t('filters.removeChip', { label: chip.label })}
            className="hover:bg-primary/20 focus-visible:ring-primary rounded-full p-0.5 transition-colors outline-none focus-visible:ring-2"
          >
            <X className="size-3" />
          </button>
        </span>
      ))}
      <div className="flex-1" />
      <span className="text-text-secondary font-mono text-xs" aria-live="polite">
        {t('loaded', { count: events.length })}
      </span>
      <Button
        variant="outline"
        icon={<Download className="size-4" />}
        onClick={() => void handleExport()}
        isLoading={isExporting}
        className="px-3 py-1.5 text-xs"
      >
        {scopedTriggers.length === 1 ? t('export.label') : t('export.labelLoaded')}
      </Button>
    </header>
  );

  if (triggersError) {
    return (
      <div className="flex flex-col gap-4">
        {header}
        <ErrorState
          title={t('errors.triggers')}
          description={t('errors.triggersDescription')}
          onRetry={refetchTriggers}
          retryLabel={t('table.retry')}
        />
      </div>
    );
  }

  if (!isLoadingTriggers && triggers.length === 0) {
    return (
      <div className="flex flex-col gap-4">
        {header}
        <EmptyState
          title={t('noTriggers.title')}
          description={t('noTriggers.description')}
          action={
            <Button variant="primary" onClick={() => navigate('/dashboard')}>
              {t('noTriggers.action')}
            </Button>
          }
        />
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      {header}

      {skippedTriggerIds.length > 0 && (
        <div
          role="status"
          className="border-warning/40 bg-warning/10 text-warning rounded-md border px-3 py-2 text-xs"
        >
          {t('errors.partial', { count: skippedTriggerIds.length })}
        </div>
      )}
      {truncated && <p className="text-text-secondary text-xs">{t('errors.truncated')}</p>}

      <section className="flex flex-col gap-1.5">
        <div className="flex flex-wrap items-center gap-2">
          <div
            className={`bg-background flex min-w-[260px] flex-1 items-center overflow-hidden rounded-md border ${
              jsonError ? 'border-error' : 'border-border'
            }`}
          >
            <label
              htmlFor="events-json-filter"
              className="border-border text-text-secondary border-r px-2.5 py-1.5 font-mono text-xs"
            >
              {t('filters.jsonLabel')}
            </label>
            <input
              id="events-json-filter"
              value={jsonText}
              onChange={(event) => setJsonText(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === 'Enter') handleApplyJson();
              }}
              placeholder={t('filters.jsonPlaceholder')}
              spellCheck={false}
              aria-invalid={jsonError !== null}
              aria-describedby={jsonError ? 'events-json-error' : undefined}
              className="text-text-primary placeholder:text-text-secondary focus-visible:ring-primary min-w-0 flex-1 bg-transparent px-2.5 py-1.5 font-mono text-xs outline-none focus-visible:ring-2"
            />
          </div>

          <Button variant="secondary" onClick={handleApplyJson} className="px-3 py-1.5 text-xs">
            {t('filters.apply')}
          </Button>
          {(jsonFilter || jsonText) && (
            <Button variant="ghost" onClick={handleClearJson} className="px-2 py-1.5 text-xs">
              {t('filters.clear')}
            </Button>
          )}
        </div>
        {jsonError && (
          <p id="events-json-error" className="text-error text-xs">
            {jsonError}
          </p>
        )}
        <div className="text-text-secondary flex flex-wrap items-center justify-between gap-2.5 font-mono text-xs">
          <span className="min-w-[240px] flex-1 break-words">
            {t('filters.request', {
              scope: scopeLabel,
              range: EVENTS_TIME_RANGE,
              filter: filterLabel,
            })}
          </span>
          <span className="shrink-0">{t('filters.reserved')}</span>
        </div>
      </section>

      {unknownScope ? (
        <div
          role="alert"
          className="border-error/40 bg-error/10 text-error flex flex-wrap items-center gap-3 rounded-md border px-3 py-2 text-xs"
        >
          <span className="min-w-0 flex-1">{t('errors.unknownScope', { id: triggerId })}</span>
          <Button variant="ghost" onClick={handleClearTriggerScope} className="px-2 py-1 text-xs">
            {t('filters.clearScope')}
          </Button>
        </div>
      ) : (
        <div className="flex flex-col items-start gap-3 lg:flex-row">
          <MetadataFacets
            fields={schema.fields}
            totalEventsAnalyzed={schema.totalEventsAnalyzed}
            source={schemaSource}
            scope={explorerScope}
            from={TIME_RANGE_TO_FROM[EVENTS_TIME_RANGE]}
            activeFilters={combinedFilter}
            isLoading={isLoadingSchema || isLoadingTriggers}
            onToggleValue={handleToggleFacet}
          />
          <EventsTable
            events={events}
            fields={tableFields}
            triggerNames={triggerNames}
            triggerColors={triggerColors}
            nextCursor={nextCursor}
            isLoading={isLoadingEvents || isLoadingTriggers}
            isFetchingNextPage={isFetchingNextPage}
            isPlaceholderData={isPlaceholderData}
            hasMore={hasMore}
            error={eventsError}
            onLoadMore={loadMore}
            onRetry={refetchEvents}
          />
        </div>
      )}
    </div>
  );
};
