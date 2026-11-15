import { Globe, Lock, Zap } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router-dom';
import { toast } from 'sonner';
import { getApiBaseUrl } from '@/shared/utils/apiBaseUrl';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { SSEConnectionState } from '../../../domain/entities/SSEEvent';
import { formatBucketLabel } from '../../../domain/models/statsModel';
import { TIME_RANGE_TO_INTERVAL, TIME_RANGE_TO_FROM, TimeRange, ChartType } from '../../../shared/constants/config';
import { CustomDateRange, calculateCustomInterval, formatDateForApi } from '../../../shared/types/dateRange';
import { CodeBlock } from '../../components/features/docs/CodeBlock';
import {
  Badge,
  Button,
  ChartTypeToggle,
  ErrorState,
  KpiCard,
  LiveStatusBubble,
  NotFound,
  Skeleton,
  TimeRangeSelector,
} from '../../components/ui';
import { Bars, LineChart } from '../../components/ui/charts';
import {
  useCreatePublicEvent,
  usePublicTrigger,
  usePublicTriggerEvents,
  usePublicTriggerStats,
} from '../../hooks/usePublicTriggers';
import { useSSEPublicTriggerEvents } from '../../hooks/useSSE';
import { useAuthStore } from '../../stores/authStore';
import { useBreadcrumbStore } from '../../stores/breadcrumbStore';
import { summarizeEventMetadata } from './publicTriggerMetadata';

const RECENT_EVENTS_LIMIT = 6;

export const PublicTriggerDetailsPage: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { t } = useTranslation('common');
  const { format: formatDate } = useDateFormatter();
  const isInAppShell = useAuthStore((state) => state.isAuthenticated);
  const setBreadcrumbs = useBreadcrumbStore((state) => state.setItems);
  const [timeRange, setTimeRange] = useState<TimeRange>('24h');
  const [chartType, setChartType] = useState<ChartType>('bar');
  const [customDateRange, setCustomDateRange] = useState<CustomDateRange | null>(null);

  const statsParams = timeRange === 'custom' && customDateRange
    ? {
        from: formatDateForApi(customDateRange.from),
        interval: calculateCustomInterval(customDateRange.from, customDateRange.to),
      }
    : {
        interval: TIME_RANGE_TO_INTERVAL[timeRange as Exclude<TimeRange, 'custom'>],
        from: TIME_RANGE_TO_FROM[timeRange as Exclude<TimeRange, 'custom'>],
      };

  const {
    data: trigger,
    isLoading: triggerLoading,
    isError: triggerError,
    refetch: refetchTrigger,
  } = usePublicTrigger(id || '');
  const { data: stats, isLoading: statsLoading } = usePublicTriggerStats(id || '', statsParams);
  const { data: eventsData } = usePublicTriggerEvents(id || '', {
    limit: RECENT_EVENTS_LIMIT,
    sort: 'desc',
    from: statsParams.from,
  });
  const createEventMutation = useCreatePublicEvent();
  const { connectionState, lastHeartbeat } = useSSEPublicTriggerEvents(id);

  const isLive = connectionState === SSEConnectionState.CONNECTED;

  useEffect(() => {
    if (!trigger) return;
    setBreadcrumbs([
      { label: t('nav.overview'), path: '/dashboard' },
      { label: t('nav.explore'), path: '/explore' },
      { label: trigger.name },
    ]);
  }, [trigger, setBreadcrumbs, t]);

  const chartData = stats?.buckets?.map((bucket) => ({
    label: formatBucketLabel(bucket.time, timeRange),
    value: bucket.count,
  })) || [];

  const totalCount = stats?.total || 0;
  const peakCount = stats?.buckets?.reduce((max, bucket) => Math.max(max, bucket.count), 0) || 0;
  const averageCount = stats?.buckets?.length ? Math.round(totalCount / stats.buckets.length) : 0;
  const recentEvents = (eventsData?.events ?? []).slice(0, RECENT_EVENTS_LIMIT);

  const rangeLabel = timeRange === 'custom' ? t('explore.custom') : timeRange.toUpperCase();
  const chartParams = timeRange === 'custom' && customDateRange
    ? `${formatDateForApi(customDateRange.from)} → ${formatDateForApi(customDateRange.to)} · ${calculateCustomInterval(customDateRange.from, customDateRange.to)}`
    : `${TIME_RANGE_TO_FROM[timeRange as Exclude<TimeRange, 'custom'>]} · ${TIME_RANGE_TO_INTERVAL[timeRange as Exclude<TimeRange, 'custom'>]}`;

  const containerClass = isInAppShell
    ? 'mx-auto flex w-full max-w-5xl flex-col gap-4'
    : 'mx-auto flex w-full max-w-5xl flex-col gap-4 p-4';

  const handleFireEvent = async () => {
    if (!id) return;
    try {
      await createEventMutation.mutateAsync({ triggerId: id });
      toast.success(t('explore.eventFired'));
    } catch {
      toast.error(t('explore.eventFireFailed'));
    }
  };

  const handleBack = () => navigate('/explore');

  if (triggerError) {
    return (
      <div className={containerClass}>
        <ErrorState
          title={t('explore.triggerNotFound')}
          onRetry={() => refetchTrigger()}
        />
      </div>
    );
  }

  if (!trigger && !triggerLoading) {
    return (
      <div className={containerClass}>
        <NotFound
          title={t('explore.triggerNotFound')}
          onBack={handleBack}
          backLabel={t('explore.goBack')}
        />
      </div>
    );
  }

  if (!trigger) {
    return (
      <div className={containerClass} aria-busy="true" data-testid="public-trigger-skeleton">
        <Skeleton className="h-8 w-56" />
        <Skeleton className="h-12 w-40" />
        <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
          {Array.from({ length: 4 }).map((_, index) => (
            <Skeleton key={index} className="h-20 w-full rounded-lg" />
          ))}
        </div>
        <Skeleton className="h-56 w-full rounded-lg" />
      </div>
    );
  }

  const triggerColor = trigger.color || 'var(--color-primary)';
  const snippet = `curl -X POST "${getApiBaseUrl()}/public/triggers/${trigger.id}/events" \\
  -H "Content-Type: application/json" \\
  -d '{"metadata": {"source": "web"}}'`;

  return (
    <div className={containerClass}>
      {/* Hero */}
      <section className="flex flex-wrap items-start gap-4">
        <div className="flex min-w-[240px] flex-1 flex-col gap-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <span
              className="size-2.5 rounded-sm"
              style={{ backgroundColor: triggerColor }}
              aria-hidden="true"
            />
            <h1 className="text-2xl font-bold tracking-tight text-text-primary">{trigger.name}</h1>
            <Badge icon={<Globe className="size-3" />}>{t('explore.publicBadge')}</Badge>
            <Badge variant={trigger.allowPublicEvents ? 'success' : 'neutral'}>
              {trigger.allowPublicEvents ? t('explore.open') : t('explore.readOnly')}
            </Badge>
          </div>
          {trigger.description && (
            <p className="text-text-secondary">{trigger.description}</p>
          )}
          <p className="mt-1 text-5xl font-bold leading-none tracking-tight text-text-primary tabular-nums">
            {trigger.totalEvents.toLocaleString()}
          </p>
          <p className="text-xs text-text-muted">{t('explore.totalEvents')}</p>
        </div>

        {trigger.allowPublicEvents ? (
          <Button
            onClick={handleFireEvent}
            disabled={createEventMutation.isPending}
            isLoading={createEventMutation.isPending}
            icon={<Zap className="size-4" />}
          >
            {t('explore.fireEvent')}
          </Button>
        ) : (
          <div className="flex items-center gap-2 rounded-md border border-border px-3 py-2 text-sm text-text-secondary">
            <Lock className="size-4" />
            {t('explore.ownerOnly')}
          </div>
        )}
      </section>

      {/* KPIs */}
      <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
        <KpiCard label={rangeLabel} value={statsLoading ? '—' : totalCount.toLocaleString()} />
        <KpiCard label={t('explore.peak')} value={statsLoading ? '—' : peakCount.toLocaleString()} />
        <KpiCard
          label={t('explore.average')}
          value={statsLoading ? '—' : averageCount.toLocaleString()}
          sub={t('explore.perBucket')}
        />
        <KpiCard label={t('explore.live')} value={isLive ? t('explore.on') : t('explore.off')} />
      </div>

      {/* Chart */}
      <section className="flex flex-col gap-3 rounded-lg border border-border bg-surface p-4">
        <div className="flex flex-wrap items-center gap-3">
          <div className="min-w-[160px] flex-1">
            <h2 className="font-semibold text-text-primary">
              {t('explore.eventsPer', { range: rangeLabel })}
            </h2>
            <p className="font-mono text-xs text-text-muted">{chartParams}</p>
          </div>
          <TimeRangeSelector
            value={timeRange}
            onChange={setTimeRange}
            customRange={customDateRange}
            onCustomRangeChange={setCustomDateRange}
          />
          <ChartTypeToggle value={chartType} onChange={setChartType} types={['bar', 'line']} />
        </div>

        {statsLoading ? (
          <Skeleton className="h-48 w-full rounded-md" />
        ) : chartType === 'bar' ? (
          <Bars data={chartData} color={triggerColor} height={200} />
        ) : (
          <LineChart data={chartData} color={triggerColor} height={200} />
        )}
      </section>

      {/* Recent events + snippet */}
      <div className="grid gap-3 md:grid-cols-2">
        <section className="flex min-w-0 flex-col rounded-lg border border-border bg-surface">
          <div className="flex items-center gap-2 px-4 py-3">
            <span
              className={`size-1.5 rounded-full ${isLive ? 'bg-accent-live' : 'bg-text-muted'}`}
              aria-hidden="true"
            />
            <h2 className="flex-1 font-semibold text-text-primary">{t('explore.recentEvents')}</h2>
            <span className="text-xs text-text-muted">{t('explore.recentEventsHint')}</span>
          </div>

          {recentEvents.length === 0 ? (
            <p className="border-t border-border px-4 py-6 text-center text-sm text-text-muted">
              {t('explore.noRecentEvents')}
            </p>
          ) : (
            <ul className="divide-y divide-border border-t border-border">
              {recentEvents.map((event, index) => {
                const summary = summarizeEventMetadata(event.metadata);
                return (
                  <li
                    key={`${event.time}-${index}`}
                    className="flex items-center gap-3 px-4 py-2 font-mono text-xs"
                  >
                    <time dateTime={event.time} className="shrink-0 text-text-muted">{formatDate(event.time)}</time>
                    <span
                      className="min-w-0 flex-1 truncate text-right text-text-secondary"
                      title={summary}
                    >
                      {summary}
                    </span>
                  </li>
                );
              })}
            </ul>
          )}
        </section>

        <section className="flex min-w-0 flex-col gap-3 rounded-lg border border-border bg-surface p-4">
          <h2 className="font-semibold text-text-primary">{t('explore.readAnywhere')}</h2>
          <CodeBlock code={snippet} language="bash" />
          <p className="text-xs text-text-secondary">{t('explore.noApiKeyNeeded')}</p>
        </section>
      </div>

      <LiveStatusBubble state={connectionState} lastHeartbeat={lastHeartbeat} />
    </div>
  );
};
