import { ChevronRight, Settings, Zap, Copy, Check } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams, useNavigate } from 'react-router-dom';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { MetadataFilters } from '../../../domain/entities/Event';
import { EmptyState } from '../../components/features/EmptyState';
import { EventsLog } from '../../components/features/EventsLog';
import { StatsCard } from '../../components/features/StatsCard';
import { StatsChart } from '../../components/features/StatsChart';
import { ChartTypeToggle } from '../../components/ui/ChartTypeToggle';
import { LiveStatusBubble } from '../../components/ui/LiveStatusBubble';
import { MetadataFilterSelector } from '../../components/ui/MetadataFilterSelector';
import { TimeRangeSelector } from '../../components/ui/TimeRangeSelector';
import { useBatchedTriggerEvent } from '../../hooks/useBatchedTriggerEvent';
import { useMetadataSchema } from '../../hooks/useMetadataSchema';
import { useHasManagePermission } from '../../hooks/usePermissions';
import { useSSETriggerEvents } from '../../hooks/useSSE';
import { useTriggerEvents } from '../../hooks/useTriggerEvents';
import { useTriggerDetailsViewModel } from '../../viewModels/useTriggerDetailsViewModel';

const TriggerIdCard: React.FC<{ id: string }> = ({ id }) => {
  const { t } = useTranslation('triggers');
  const [copied, setCopied] = useState(false);

  const handleCopy = () => {
    navigator.clipboard.writeText(id);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  const short = `${id.slice(0, 8)}…${id.slice(-4)}`;

  return (
    <div className="bg-surface border border-border rounded-xl p-6 flex flex-col gap-3">
      <span className="text-text-muted text-xs uppercase tracking-wider font-medium">{t('details.card.triggerId')}</span>
      <div className="flex items-center gap-2 mt-1">
        <span className="text-text-primary font-mono text-xl font-bold leading-none">{short}</span>
        <button
          onClick={handleCopy}
          className="text-text-muted hover:text-text-primary transition-colors"
          title={t('details.card.copyId')}
        >
          {copied ? <Check className="w-3.5 h-3.5 text-success" /> : <Copy className="w-3.5 h-3.5" />}
        </button>
      </div>
    </div>
  );
};

export const TriggerDetailsPage: React.FC = () => {
  const { t } = useTranslation('triggers');
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { hasManagePermission } = useHasManagePermission(id || '');
  const { format: formatDate } = useDateFormatter();
  const {
    trigger,
    timeRange,
    setTimeRange,
    chartType,
    setChartType,
    customDateRange,
    setCustomDateRange,
    isLoading,
    totalCount,
    handleBack,
    formatBucket,
  } = useTriggerDetailsViewModel(id);
  const { connectionState, lastHeartbeat } = useSSETriggerEvents(id);
  const { trigger: triggerEvent, isSending } = useBatchedTriggerEvent(250);
  const [metadataFilters, setMetadataFilters] = useState<MetadataFilters>({});
  const { data: metadataSchema, isLoading: isLoadingSchema } = useMetadataSchema(id);
  const {
    data: eventsData,
    isLoading: isLoadingEvents,
    isFetchingNextPage,
    hasNextPage,
    fetchNextPage,
  } = useTriggerEvents(id, {
    timeRange,
    customRange: customDateRange,
    filter:
      Object.keys(metadataFilters).length > 0
        ? JSON.stringify(metadataFilters)
        : undefined,
  });

  const events = eventsData?.pages.flatMap((page) => page.events) ?? [];
  const isEventsEmpty = !isLoadingEvents && events.length === 0;

  const handleRemoveFilter = (field: string) => {
    const newFilters = { ...metadataFilters };
    delete newFilters[field];
    setMetadataFilters(newFilters);
  };

  const handleFire = (count: number) => {
    if (!id || !trigger) return;
    Array.from({ length: count }).forEach(() =>
      triggerEvent(id, undefined, trigger.eventMode)
    );
  };

  const chartData =
    trigger?.buckets?.map((bucket) => ({
      bucket: bucket.time,
      count: bucket.count,
    })) || [];

  if (!trigger && !isLoading) {
    return (
      <div className="flex items-center justify-center h-full p-10">
        <EmptyState
          title={t('details.notFound')}
          description={t('details.notFoundDesc')}
        />
      </div>
    );
  }

  if (!trigger) {
    return (
      <div className="text-text-primary p-10 text-center font-sans">
        {t('details.loading', 'Loading...')}
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-6 max-w-7xl mx-auto w-full">

      {/* Breadcrumb + Settings */}
      <div className="flex items-center justify-between">
        <nav className="flex items-center gap-1.5 text-sm font-sans text-text-muted">
          <button
            onClick={handleBack}
            className="hover:text-text-primary transition-colors"
          >
            {t('details.breadcrumb.dashboard')}
          </button>
          <ChevronRight className="w-3.5 h-3.5" />
          <span className="text-text-secondary">{trigger.name}</span>
        </nav>
        {hasManagePermission && (
          <Button
            variant="outline"
            size="sm"
            onClick={() => navigate(`/trigger/${id}/settings`)}
            className="flex items-center gap-2"
          >
            <Settings className="w-4 h-4" />
            {t('details.settings', 'Settings')}
          </Button>
        )}
      </div>

      {/* Page header */}
      <div className="flex flex-col gap-1">
        <div className="flex items-center gap-3">
          <h1 className="font-display text-2xl font-bold text-text-primary">
            {trigger.name}
          </h1>
          <Badge
            variant="outline"
            className="flex items-center gap-1.5 text-accent-live border-accent-live/30 text-xs"
          >
            <span className="w-1.5 h-1.5 rounded-full bg-accent-live animate-pulse" />
            {t('details.live')}
          </Badge>
        </div>
        <p className="text-4xl font-display font-bold text-primary leading-tight">
          {isLoading ? '...' : trigger.totalEvents.toLocaleString()}
        </p>
      </div>

      {/* Quick actions */}
      <section>
        <h2 className="text-sm font-medium uppercase tracking-wider text-text-secondary mb-3 font-sans">
          {t('details.sections.quickActions', 'Quick Actions')}
        </h2>
        <div className="rounded-xl border border-border bg-surface p-5 space-y-4">
          <div className="flex items-center justify-between gap-3">
            <p className="text-text-muted text-sm font-sans">
              {t('details.quickActions.subtitle', 'Fire events manually for testing.')}
            </p>
            {trigger.eventMode !== 'both' && (
              <span
                className={`px-2 py-1 text-xs rounded-full font-medium font-sans ${
                  trigger.eventMode === 'click'
                    ? 'bg-amber-500/20 text-amber-400'
                    : 'bg-purple-500/20 text-purple-400'
                }`}
              >
                {trigger.eventMode === 'click'
                  ? t('details.clickOnly', 'Click only')
                  : t('details.batchOnly', 'Batch only')}
              </span>
            )}
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            {trigger.eventMode !== 'batch' && (
              <Button
                className="h-12 flex items-center gap-2"
                onClick={() => handleFire(1)}
                disabled={isSending}
              >
                <Zap className="w-4 h-4" />
                {t('details.quickActions.fireEvent', 'Fire Event')}
              </Button>
            )}
            {trigger.eventMode !== 'click' && (
              <>
                <Button
                  variant="outline"
                  className="h-12"
                  onClick={() => handleFire(5)}
                  disabled={isSending}
                >
                  {t('details.quickActions.fire5', 'Fire × 5')}
                </Button>
                <Button
                  variant="outline"
                  className="h-12"
                  onClick={() => handleFire(10)}
                  disabled={isSending}
                >
                  {t('details.quickActions.fire10', 'Fire × 10')}
                </Button>
              </>
            )}
          </div>
          {trigger.maxBatchSize && trigger.eventMode !== 'click' && (
            <p className="text-text-muted text-xs font-sans">
              {t('details.customBatchLimit', { maxBatchSize: trigger.maxBatchSize })}
            </p>
          )}
        </div>
      </section>

      {/* Stats row */}
      <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
        <StatsCard
          label={t('details.allTimeEvents', 'All-time events')}
          value={isLoading ? '...' : trigger.totalEvents}
        />
        <StatsCard
          label={t('details.events', { range: timeRange })}
          value={isLoading ? '...' : totalCount}
        />
        <TriggerIdCard id={trigger.id} />
      </div>

      {/* Chart */}
      <section>
        <h2 className="text-sm font-medium uppercase tracking-wider text-text-secondary mb-3 font-sans">
          {t('details.sections.statistics', 'Statistics')}
        </h2>
        <div className="rounded-xl border border-border bg-surface p-6">
          <div className="flex flex-col sm:flex-row justify-between items-start sm:items-center mb-6 gap-4">
            <p className="text-text-muted text-sm font-sans">
              {t('details.events', { range: timeRange })}
            </p>
            <div className="flex items-center gap-2">
              <TimeRangeSelector
                value={timeRange}
                onChange={setTimeRange}
                customRange={customDateRange}
                onCustomRangeChange={setCustomDateRange}
              />
              <ChartTypeToggle value={chartType} onChange={setChartType} />
            </div>
          </div>
          <StatsChart
            data={chartData}
            chartType={chartType}
            strokeColor={trigger.strokeColor || 'var(--color-primary)'}
            isLoading={isLoading}
            formatBucket={formatBucket}
            formatDate={formatDate}
          />
        </div>
      </section>

      {/* Events log */}
      <section>
        <div className="flex items-center justify-between mb-3">
          <h2 className="text-sm font-medium uppercase tracking-wider text-text-secondary font-sans">
            {t('details.sections.events', 'Recent Events')}
          </h2>
          {metadataSchema?.fields && (
            <MetadataFilterSelector
              fields={metadataSchema.fields}
              filters={metadataFilters}
              onChange={setMetadataFilters}
              isLoading={isLoadingSchema}
            />
          )}
        </div>
        <div className="rounded-xl border border-border bg-surface p-4 min-h-[300px]">
          {isEventsEmpty ? (
            <EmptyState
              title={t('details.emptyState.title')}
              description={t('details.emptyState.description')}
            />
          ) : (
            <EventsLog
              events={events}
              isLoading={isLoadingEvents}
              isFetchingNextPage={isFetchingNextPage}
              hasNextPage={hasNextPage ?? false}
              onLoadMore={() => fetchNextPage()}
              isEmpty={isEventsEmpty}
              filters={metadataFilters}
              onRemoveFilter={handleRemoveFilter}
            />
          )}
        </div>
      </section>

      <LiveStatusBubble state={connectionState} lastHeartbeat={lastHeartbeat} />
    </div>
  );
};
