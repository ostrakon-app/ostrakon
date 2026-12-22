import { Globe, Lock, Zap } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router-dom';
import { toast } from 'sonner';
import { TIME_RANGE_TO_MS, TimeRange } from '@/shared/constants/config';
import type { CustomDateRange } from '@/shared/types/dateRange';
import { getApiBaseUrl } from '@/shared/utils/apiBaseUrl';
import { resolveChartColor } from '@/shared/utils/chartColor';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { SSEConnectionState } from '../../../domain/entities/SSEEvent';
import { formatBucketLabel } from '../../../domain/models/statsModel';
import { ChartControls } from '../../components/features/ChartControls';
import { CodeBlock } from '../../components/features/docs/CodeBlock';
import { PublicPanes } from '../../components/features/PublicPanes';
import {
  Badge,
  Button,
  ErrorState,
  KpiCard,
  LiveStatusBubble,
  NotFound,
  Skeleton,
  StatsErrorBar,
} from '../../components/ui';
import { AreaChart, Bars, LineChart } from '../../components/ui/charts';
import { useChartControls } from '../../hooks/useChartControls';
import { useIsAuthenticated } from '../../hooks/useIsAuthenticated';
import {
  useCreatePublicEvent,
  usePublicTrigger,
  usePublicTriggerEvents,
  usePublicTriggerStats,
} from '../../hooks/usePublicTriggers';
import { useSSEPublicTriggerEvents } from '../../hooks/useSSE';
import { summarizeEventMetadata } from './publicTriggerMetadata';

const RECENT_EVENTS_LIMIT = 6;
// The public events list only covers the last 30 days, whatever the chart shows.
const EVENTS_WINDOW_MS = TIME_RANGE_TO_MS['30d'];

const startsBeforeEventsWindow = (timeRange: TimeRange, customRange: CustomDateRange | null) => {
  if (timeRange !== 'custom') return TIME_RANGE_TO_MS[timeRange] > EVENTS_WINDOW_MS;
  return !!customRange && customRange.from.getTime() < Date.now() - EVENTS_WINDOW_MS;
};

// The empty text has to hold for the range shown and for what the list can reach.
const emptyEventsKey = (timeRange: TimeRange, customRange: CustomDateRange | null) => {
  const isShorter = startsBeforeEventsWindow(timeRange, customRange);
  if (timeRange !== 'custom' || !customRange) {
    return isShorter ? 'explore.noEventsInListWindow' : 'explore.noRecentEvents';
  }
  const now = Date.now();
  const end = customRange.to.getTime();
  if (end < now - EVENTS_WINDOW_MS) return 'explore.rangeOlderThanList';
  if (!isShorter) return 'events:table.empty';
  return end < now ? 'explore.noEventsInRangeWindow' : 'explore.noEventsInListWindow';
};

export const PublicTriggerDetailsPage: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { t, i18n } = useTranslation('common');
  const { format: formatDate } = useDateFormatter();
  const isInAppShell = useIsAuthenticated();
  const controls = useChartControls();

  const {
    data: trigger,
    isLoading: triggerLoading,
    isError: triggerError,
    refetch: refetchTrigger,
  } = usePublicTrigger(id || '');
  const { data: stats, isLoading: statsLoading } = usePublicTriggerStats(
    id || '',
    controls.queryParams,
  );
  const {
    data: eventsData,
    isError: eventsError,
    refetch: refetchEvents,
  } = usePublicTriggerEvents(id || '', {
    limit: RECENT_EVENTS_LIMIT,
    sort: 'desc',
    from: controls.queryParams.from,
    to: controls.queryParams.to,
  });
  const createEventMutation = useCreatePublicEvent();
  const { connectionState, lastHeartbeat } = useSSEPublicTriggerEvents(id);

  const isLive = connectionState === SSEConnectionState.CONNECTED;

  const chartData = stats?.buckets?.map((bucket) => ({
    label: formatBucketLabel(bucket.time, controls.timeRange, i18n.language),
    value: bucket.count,
  })) || [];

  const totalCount = stats?.total || 0;
  const peakCount = stats?.buckets?.reduce((max, bucket) => Math.max(max, bucket.count), 0) || 0;
  const averageCount = stats?.buckets?.length ? Math.round(totalCount / stats.buckets.length) : 0;
  const recentEvents = (eventsData?.events ?? []).slice(0, RECENT_EVENTS_LIMIT);

  const listIsShorter = startsBeforeEventsWindow(controls.timeRange, controls.customRange);
  const rangeLabel = controls.timeRange === 'custom' ? t('explore.custom') : controls.timeRange.toUpperCase();
  const chartParams = controls.queryParams.to
    ? `${controls.queryParams.from} → ${controls.queryParams.to} · ${controls.interval}`
    : `${controls.queryParams.from} · ${controls.interval}`;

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
        <div className="grid grid-cols-[repeat(auto-fit,minmax(160px,1fr))] gap-3">
          {Array.from({ length: 4 }).map((_, index) => (
            <Skeleton key={index} className="h-20 w-full rounded-lg" />
          ))}
        </div>
        <Skeleton className="h-56 w-full rounded-lg" />
      </div>
    );
  }

  const triggerColor = resolveChartColor(trigger.color).cssVar;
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
          {(trigger.description || trigger.owner) && (
            <p className="text-text-secondary">
              {trigger.description}
              {trigger.owner && (
                <span className="ml-1.5 font-mono text-xs text-text-secondary">
                  {t('explore.byOwner', { owner: trigger.owner })}
                </span>
              )}
            </p>
          )}
          <p className="mt-1 text-display font-bold leading-none tracking-tight text-text-primary tabular-nums">
            {trigger.totalEvents.toLocaleString()}
          </p>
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
      <div className="grid grid-cols-[repeat(auto-fit,minmax(160px,1fr))] gap-3">
        <KpiCard size="md" label={rangeLabel} value={statsLoading ? '—' : totalCount.toLocaleString()} />
        <KpiCard size="md" label={t('explore.peak')} value={statsLoading ? '—' : peakCount.toLocaleString()} />
        <KpiCard
          size="md"
          label={t('explore.average')}
          value={statsLoading ? '—' : averageCount.toLocaleString()}
          sub={t('explore.perBucket')}
        />
        <KpiCard size="md" label={t('explore.live')} value={isLive ? t('explore.on') : t('explore.off')} />
      </div>

      {/* Chart */}
      <section className="flex flex-col gap-3 rounded-lg border border-border bg-surface p-4">
        <div className="flex flex-wrap items-center gap-3">
          <div className="min-w-[160px] flex-1">
            <h2 className="font-semibold text-text-primary">
              {t('explore.eventsPer', { range: rangeLabel })}
            </h2>
            <p className="font-mono text-xs text-text-secondary">{chartParams}</p>
          </div>
          <ChartControls controls={controls} />
        </div>

        {statsLoading ? (
          <Skeleton className="h-48 w-full rounded-md" />
        ) : controls.chartType === 'bar' ? (
          <Bars data={chartData} color={triggerColor} height={150} />
        ) : controls.chartType === 'line' ? (
          <LineChart data={chartData} color={triggerColor} height={150} />
        ) : (
          <AreaChart data={chartData} color={triggerColor} height={150} />
        )}
      </section>

      {/* Public panes the owner chose to show */}
      <PublicPanes triggerId={trigger.id} color={triggerColor} pageWindow={controls.queryParams} />

      {/* Recent events + snippet */}
      <div className="grid gap-3 md:grid-cols-2">
        <section className="flex min-w-0 flex-col rounded-lg border border-border bg-surface">
          <div className="flex items-center gap-2 px-4 py-3">
            <span
              className={`size-1.5 rounded-full ${isLive ? 'bg-accent-live' : 'bg-text-muted'}`}
              aria-hidden="true"
            />
            <h2 className="flex-1 font-semibold text-text-primary">{t('explore.recentEvents')}</h2>
            <span className="text-xs text-text-secondary">{t('explore.recentEventsHint')}</span>
          </div>

          {!eventsData ? (
            eventsError ? (
              <div className="border-t border-border p-3">
                <StatsErrorBar message={t('events:table.error')} onRetry={() => refetchEvents()} />
              </div>
            ) : (
              <p role="status" className="border-t border-border px-4 py-6 text-center text-sm text-text-secondary">
                {t('triggers:explore.loading')}
              </p>
            )
          ) : recentEvents.length === 0 ? (
            <p role="status" className="border-t border-border px-4 py-6 text-center text-sm text-text-secondary">
              {t(emptyEventsKey(controls.timeRange, controls.customRange))}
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
                    <time dateTime={event.time} className="shrink-0 text-text-secondary">{formatDate(event.time)}</time>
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

          {listIsShorter && recentEvents.length > 0 && (
            <p className="border-t border-border px-4 py-2 text-xs text-text-secondary">
              {t('explore.recentEventsWindowHint')}
            </p>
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
