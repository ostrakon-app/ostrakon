import { Download, X } from 'lucide-react';
import React, { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { MetadataFilters } from '@/domain/entities/Event';
import { EmptyState } from '@/presentation/components/features/EmptyState';
import { Button, ErrorState } from '@/presentation/components/ui';
import { TimeRange } from '@/shared/constants/config';
import { CustomDateRange } from '@/shared/types/dateRange';
import {
  allowedIntervals,
  buildEventsCsv,
  computeTableFields,
  minIntervalForRange,
  resolveInterval,
} from './eventsExplorerModel';
import { EventsStatsPanel } from './EventsStatsPanel';
import { EventsTable } from './EventsTable';
import { MetadataFacets } from './MetadataFacets';
import { useEventsExplorer } from './useEventsExplorer';

interface FilterChip {
  key: string;
  label: string;
  onRemove: () => void;
}

export const EventsPage: React.FC = () => {
  const { t } = useTranslation('events');
  const navigate = useNavigate();

  const [timeRange, setTimeRange] = useState<TimeRange>('24h');
  const [customRange, setCustomRange] = useState<CustomDateRange | null>(null);
  const [intervalOverride, setIntervalOverride] = useState<string | null>(null);
  const [triggerId, setTriggerId] = useState<string | null>(null);
  const [jsonText, setJsonText] = useState('');
  const [jsonFilter, setJsonFilter] = useState<MetadataFilters | null>(null);
  const [jsonError, setJsonError] = useState<string | null>(null);
  const [facetFilters, setFacetFilters] = useState<MetadataFilters>({});

  const minInterval = useMemo(
    () => minIntervalForRange(timeRange, customRange),
    [timeRange, customRange],
  );
  const interval = useMemo(
    () => resolveInterval(intervalOverride ?? minInterval, minInterval),
    [intervalOverride, minInterval],
  );
  const intervals = useMemo(() => allowedIntervals(minInterval), [minInterval]);

  const combinedFilter = useMemo<MetadataFilters>(
    () => ({ ...(jsonFilter ?? {}), ...facetFilters }),
    [jsonFilter, facetFilters],
  );

  const {
    triggers,
    isLoadingTriggers,
    triggersError,
    refetchTriggers,
    events,
    schema,
    stats,
    nextCursor,
    isLoadingEvents,
    isFetchingNextPage,
    isPlaceholderData,
    hasMore,
    loadMore,
    eventsError,
    refetchEvents,
    failedTriggerIds,
    isLoadingSchema,
    isLoadingStats,
  } = useEventsExplorer({
    timeRange,
    customRange,
    interval,
    triggerId,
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

  const handleTimeRangeChange = (range: TimeRange) => {
    setTimeRange(range);
    setIntervalOverride(null);
  };

  const handleCustomRangeChange = (range: CustomDateRange) => {
    setCustomRange(range);
    setIntervalOverride(null);
  };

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

  const handleExport = () => {
    if (events.length === 0) {
      toast.error(t('export.empty'));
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
    toast.success(t('export.success', { count: events.length }));
  };

  const chips: FilterChip[] = [];
  if (triggerId) {
    chips.push({
      key: `trigger-${triggerId}`,
      label: t('filters.chipTrigger', { name: triggerNames[triggerId] ?? triggerId }),
      onRemove: () => setTriggerId(null),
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

  if (triggersError) {
    return (
      <ErrorState
        title={t('errors.triggers')}
        description={t('errors.triggersDescription')}
        onRetry={refetchTriggers}
        retryLabel={t('table.retry')}
      />
    );
  }

  if (!isLoadingTriggers && triggers.length === 0) {
    return (
      <EmptyState
        title={t('noTriggers.title')}
        description={t('noTriggers.description')}
        action={
          <Button variant="primary" onClick={() => navigate('/dashboard')}>
            {t('noTriggers.action')}
          </Button>
        }
      />
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <header className="flex flex-wrap items-center gap-3">
        <div className="min-w-[220px] flex-1">
          <h1 className="text-text-primary text-2xl font-bold tracking-tight">{t('title')}</h1>
          <p className="text-text-secondary text-sm">{t('subtitle')}</p>
        </div>
        <span className="text-text-secondary font-mono text-xs" aria-live="polite">
          {t('loaded', { count: events.length })}
        </span>
        <Button
          variant="outline"
          icon={<Download className="size-4" />}
          onClick={handleExport}
          className="px-3 py-1.5 text-xs"
        >
          {t('export.label')}
        </Button>
      </header>

      <EventsStatsPanel
        total={stats.total}
        buckets={stats.buckets}
        isLoading={isLoadingStats || isLoadingTriggers}
        timeRange={timeRange}
        onTimeRangeChange={handleTimeRangeChange}
        customRange={customRange}
        onCustomRangeChange={handleCustomRangeChange}
        interval={interval}
        intervals={intervals}
        onIntervalChange={setIntervalOverride}
      />

      {failedTriggerIds.length > 0 && (
        <div
          role="status"
          className="border-warning/40 bg-warning/10 text-warning rounded-md border px-3 py-2 text-xs"
        >
          {t('errors.partial', { count: failedTriggerIds.length })}
        </div>
      )}

      <section className="border-border bg-surface flex flex-col gap-2 rounded-lg border p-3">
        <div className="flex flex-wrap items-center gap-2">
          <label
            htmlFor="events-trigger-scope"
            className="text-text-muted text-xs font-medium tracking-widest uppercase"
          >
            {t('filters.triggerScope')}
          </label>
          <select
            id="events-trigger-scope"
            value={triggerId ?? ''}
            onChange={(event) => setTriggerId(event.target.value || null)}
            className="border-border bg-background text-text-primary focus-visible:ring-primary max-w-[220px] rounded-md border px-2 py-1.5 text-xs outline-none focus-visible:ring-2"
          >
            <option value="">{t('filters.allTriggers')}</option>
            {triggers.map((trigger) => (
              <option key={trigger.id} value={trigger.id}>
                {trigger.name}
              </option>
            ))}
          </select>

          <div className="border-border bg-background flex min-w-[260px] flex-1 items-center overflow-hidden rounded-md border">
            <label
              htmlFor="events-json-filter"
              className="border-border text-text-muted border-r px-2.5 py-1.5 font-mono text-xs"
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
              className="text-text-primary placeholder:text-text-muted focus-visible:ring-primary min-w-0 flex-1 bg-transparent px-2.5 py-1.5 font-mono text-xs outline-none focus-visible:ring-2"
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
        <p className="text-text-muted font-mono text-xs">{t('filters.reserved')}</p>
      </section>

      {chips.length > 0 && (
        <div className="flex flex-wrap items-center gap-2">
          {chips.map((chip) => (
            <span
              key={chip.key}
              className="border-primary/40 bg-primary/10 text-primary inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 font-mono text-xs"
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
        </div>
      )}

      <div className="flex flex-col items-start gap-3 lg:flex-row">
        <MetadataFacets
          fields={schema.fields}
          totalEventsAnalyzed={schema.totalEventsAnalyzed}
          events={events}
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
    </div>
  );
};
