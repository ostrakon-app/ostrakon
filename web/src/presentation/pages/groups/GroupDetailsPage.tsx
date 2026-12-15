import { useQuery } from '@tanstack/react-query';
import { Zap } from 'lucide-react';
import React, { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import type { TriggerWithStats } from '@/domain/entities/Trigger';
import { buildSlots } from '@/domain/models/chartSlots';
import { buildSparkline } from '@/domain/models/dashboardModel';
import { pageRangeLabel, pageRangeWindow } from '@/domain/models/pageRange';
import { formatBucketLabel } from '@/domain/models/statsModel';
import { enrichTriggerWithStats } from '@/domain/models/triggerModel';
import { eventRepository } from '@/infrastructure/repositories';
import { ChartControls } from '@/presentation/components/features/ChartControls';
import { EmptyState } from '@/presentation/components/features/EmptyState';
import { groupIconNode } from '@/presentation/components/features/groupIcons';
import { PageRangePicker } from '@/presentation/components/features/PageRangePicker';
import { PinnedPanes } from '@/presentation/components/features/PinnedPanes';
import { StatsChart } from '@/presentation/components/features/StatsChart';
import { TriggerOwnerBadge } from '@/presentation/components/features/TriggerOwnerBadge';
import { NotFound } from '@/presentation/components/ui/NotFound';
import { Skeleton } from '@/presentation/components/ui/Skeleton';
import { StatsErrorBar } from '@/presentation/components/ui/StatsErrorBar';
import {
  DataTable,
  SparklineCell,
  type TableColumn,
  type TableRow,
} from '@/presentation/components/ui/Table';
import { Tabs, type TabItem } from '@/presentation/components/ui/Tabs';
import { useBatchedTriggerEvent } from '@/presentation/hooks/useBatchedTriggerEvent';
import { useChartControls } from '@/presentation/hooks/useChartControls';
import { useGroupLiveEvents } from '@/presentation/hooks/useGroupLiveEvents';
import { useGroup, useGroupStats, useGroupTriggers } from '@/presentation/hooks/useGroups';
import { usePageRange } from '@/presentation/hooks/usePageRange';
import { INTERVAL_MS, TIME_RANGE_TO_MS, TimeRange } from '@/shared/constants/config';
import { formatDateForInput } from '@/shared/types/dateRange';
import { resolveChartColor } from '@/shared/utils/chartColor';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { GroupEventsTab } from './GroupEventsTab';
import { GroupExploreTab } from './GroupExploreTab';

// Per-trigger stats power the 24h column and the 12h sparkline.
const TRIGGER_STATS = { from: 'now-24h', interval: '1h' };

export const GroupDetailsPage: React.FC = () => {
  const { t, i18n } = useTranslation(['triggers', 'common']);
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const { format: formatDate } = useDateFormatter();
  const { trigger: fireTrigger } = useBatchedTriggerEvent(250);

  const controls = useChartControls({ range: usePageRange() });
  // Ticking clock so the moving edge of the window advances with the buckets.
  const [nowMs, setNowMs] = useState(() => Date.now());

  useEffect(() => {
    const timer = window.setInterval(() => setNowMs(Date.now()), 30_000);
    return () => window.clearInterval(timer);
  }, []);

  const statsParams = controls.queryParams;
  const { data: group, isLoading: isLoadingGroup } = useGroup(id ?? '');
  const { data: stats, isLoading: isLoadingStats } = useGroupStats(id ?? '', statsParams);
  const { data: groupTriggerList, isLoading: isLoadingGroupTriggers } = useGroupTriggers(id ?? '');

  const groupTriggers = useMemo(
    () => (groupTriggerList ?? []).filter((trigger) => trigger.groupId === id),
    [groupTriggerList, id],
  );

  const groupTriggerIds = useMemo(() => groupTriggers.map((trigger) => trigger.id), [groupTriggers]);
  useGroupLiveEvents(group, groupTriggerIds);

  // 24h stats of the group's triggers in ONE call (group scope, by trigger).
  // The data is a map by trigger id that useGroupLiveEvents patches in place.
  const {
    data: triggerStats,
    isLoading: isLoadingTriggerStats,
    isError: isTriggerStatsError,
    refetch: refetchTriggerStats,
  } = useQuery({
    queryKey: ['group', id, 'trigger-stats', TRIGGER_STATS],
    queryFn: () => eventRepository.getScopedStats({ groupId: id ?? '' }, TRIGGER_STATS),
    enabled: !!id,
  });

  // A trigger with no entry (skipped, or past the cap, or the call failed) is
  // unknown: flagged, never drawn as 0 events.
  const triggers: TriggerWithStats[] = useMemo(
    () =>
      groupTriggers.map((trigger) => {
        const buckets = triggerStats?.triggers[trigger.id];
        return buckets
          ? enrichTriggerWithStats(trigger, buckets)
          : { ...enrichTriggerWithStats(trigger, []), statsUnavailable: true };
      }),
    [groupTriggers, triggerStats],
  );

  const isLoadingTriggers = isLoadingGroupTriggers || isLoadingTriggerStats;

  // Align the moving edge to the bucket grid so the axis only moves when a new
  // bucket starts, and span the whole window (24 hourly slots for 24h/1h).
  const customRange = controls.customRange;
  const intervalMs = INTERVAL_MS[controls.interval];
  const isCustomWindow = controls.timeRange === 'custom' && customRange !== null;
  const windowEnd = isCustomWindow
    ? customRange.to.getTime()
    : Math.floor(nowMs / intervalMs) * intervalMs;
  const windowStart = isCustomWindow
    ? customRange.from.getTime()
    : windowEnd - TIME_RANGE_TO_MS[controls.timeRange as Exclude<TimeRange, 'custom'>] + intervalMs;

  // The stats endpoint only returns non-empty buckets; zero-fill the rest of the
  // window so a single bucket does not stretch into one full-width bar.
  const chartData = useMemo(() => {
    const buckets = stats?.buckets ?? [];
    const bucketTimes = buckets
      .map((bucket) => new Date(bucket.time).getTime())
      .filter((time) => !Number.isNaN(time));
    const slots = buildSlots({ fromMs: windowStart, toMs: windowEnd, intervalMs }, bucketTimes);
    const indexBySlot = new Map(slots.map((slot, index) => [slot, index]));
    const counts = new Array<number>(slots.length).fill(0);

    for (const bucket of buckets) {
      const index = indexBySlot.get(new Date(bucket.time).getTime());
      if (index !== undefined) counts[index] += bucket.count;
    }

    return slots.map((slot, index) => ({
      bucket: new Date(slot).toISOString(),
      count: counts[index],
    }));
  }, [stats?.buckets, windowStart, windowEnd, intervalMs]);

  if (!group && isLoadingGroup) {
    return (
      <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
        <Skeleton className="h-10 w-64" />
        <Skeleton className="h-10 w-full" />
        <Skeleton className="h-72 w-full" />
      </div>
    );
  }

  if (!group) {
    return (
      <div className="flex h-full items-center justify-center p-10">
        <NotFound title={t('groups.details.title')} description={t('groups.details.noTriggers')} />
      </div>
    );
  }

  const total24h = triggers.reduce((sum, trigger) => sum + trigger.count, 0);
  const hasUnavailable = triggers.some((trigger) => trigger.statsUnavailable);
  const triggerCount = isLoadingGroupTriggers ? group.triggerCount : triggers.length;
  const formatBucket = (bucket: string) => formatBucketLabel(bucket, controls.timeRange, i18n.language);
  const shareOf = (count: number) => (total24h > 0 ? Math.round((count / total24h) * 100) : 0);

  const rangeLabel =
    controls.timeRange === 'custom' ? t('chartControls.custom') : controls.timeRange;
  const fromLabel =
    controls.timeRange === 'custom' && controls.customRange
      ? formatDateForInput(controls.customRange.from)
      : controls.queryParams.from;

  const columns: TableColumn[] = [
    { id: 'trigger', label: t('groups.details.table.trigger') },
    { id: 'share', label: t('groups.details.table.share') },
    { id: 'trend', label: t('groups.details.table.trend') },
    { id: 'count24h', label: t('groups.details.table.count24h'), align: 'right' },
    { id: 'allTime', label: t('groups.details.table.allTime'), align: 'right' },
    { id: 'fire', label: '' },
  ];

  const rows: TableRow[] = triggers.map((trigger) => {
    const share = shareOf(trigger.count);
    return {
      id: trigger.id,
      trigger: (
        <span className="flex min-w-0 items-center gap-2">
          <span className="text-text-primary truncate font-mono text-xs">{trigger.name}</span>
          {trigger.ownerType === 'tenant' && <TriggerOwnerBadge trigger={trigger} />}
        </span>
      ),
      share: (
        <div className="flex min-w-[120px] items-center gap-2">
          <div className="bg-border h-1 flex-1 overflow-hidden rounded-sm">
            <div
              className="h-1 rounded-sm"
              style={{
                width: `${share}%`,
                backgroundColor: resolveChartColor(trigger.color).cssVar,
              }}
            />
          </div>
          <span className="text-text-secondary w-9 text-right font-mono text-xs tabular-nums">
            {share}%
          </span>
        </div>
      ),
      trend: (
        <SparklineCell
          data={buildSparkline(trigger.buckets, nowMs, 12)}
          unavailable={trigger.statsUnavailable}
          color={trigger.strokeColor || 'var(--color-primary)'}
        />
      ),
      count24h: (
        <span className="tabular-nums">
          {trigger.statsUnavailable ? '—' : trigger.count.toLocaleString()}
        </span>
      ),
      allTime: (
        <span className="text-text-primary font-semibold tabular-nums">
          {trigger.totalEvents.toLocaleString()}
        </span>
      ),
      fire: (
        <button
          type="button"
          onClick={(event) => {
            event.stopPropagation();
            fireTrigger(trigger.id, undefined, trigger.eventMode);
          }}
          title={t('groups.details.table.fireTitle', { name: trigger.name })}
          aria-label={t('groups.details.table.fireTitle', { name: trigger.name })}
          className="border-border text-primary-text hover:border-primary focus-visible:ring-primary inline-flex items-center gap-1 justify-self-end rounded-md border px-2 py-0.5 text-xs font-medium transition-colors outline-none focus-visible:ring-2"
        >
          <Zap className="size-3" />
          {t('groups.details.table.fire')}
        </button>
      ),
    };
  });

  const exploreHref = `/group/${id}?tab=explore`;

  const tabs: TabItem[] = [
    {
      id: 'overview',
      label: t('groups.details.overview'),
      content: (
        <div className="flex flex-col gap-4">
          <PageRangePicker range={controls} />

          <section className="border-border bg-surface rounded-lg border p-4">
            <div className="mb-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <div>
                <h2 className="text-text-primary text-sm font-semibold">
                  {t('groups.details.chart.titlePer', { per: rangeLabel })}
                </h2>
                <p className="text-text-secondary font-mono text-xs">
                  {t('groups.details.chart.params', {
                    from: fromLabel,
                    interval: controls.interval,
                  })}
                </p>
              </div>
              <ChartControls controls={controls} hideRange />
            </div>
            <StatsChart
              data={chartData}
              chartType={controls.chartType}
              strokeColor={resolveChartColor(group.color).cssVar}
              isLoading={isLoadingStats}
              formatBucket={formatBucket}
              formatDate={formatDate}
              height={150}
            />
          </section>

          {isLoadingTriggers ? (
            <Skeleton className="h-40 w-full rounded-lg" />
          ) : triggers.length === 0 ? (
            <div className="border-border bg-surface rounded-lg border border-dashed px-5 py-10">
              <EmptyState title={t('groups.details.noTriggers')} />
            </div>
          ) : (
            <>
              {isTriggerStatsError && (
                <StatsErrorBar
                  message={t('groups.details.statsError')}
                  onRetry={() => refetchTriggerStats()}
                />
              )}
              <DataTable
                columns={columns}
                rows={rows}
                rowKey={(row) => String(row.id)}
                onRowClick={(row) => navigate(`/trigger/${String(row.id)}`)}
              />
            </>
          )}

          <PinnedPanes
            filter={{ scopeType: 'group', scopeId: group.id }}
            showScopeBadge={false}
            pageWindow={pageRangeWindow(controls)}
            pageRangeLabel={pageRangeLabel(controls)}
            header={
              <div className="flex flex-wrap items-baseline gap-2.5">
                <h2 className="text-text-primary text-sm font-semibold">
                  {t('groups.details.panes.title')}
                </h2>
                <span className="text-text-secondary text-xs">
                  {t('groups.details.panes.subtitle')}
                </span>
                <div className="flex-1" />
                <Link
                  to={exploreHref}
                  className="text-primary-text hover:text-primary-hover focus-visible:ring-primary rounded text-xs transition-colors focus-visible:ring-2"
                >
                  {t('groups.details.panes.new')}
                </Link>
              </div>
            }
            emptyState={
              <Link
                to={exploreHref}
                className="border-border-strong text-text-secondary hover:border-primary hover:text-text-primary focus-visible:ring-primary block rounded-lg border border-dashed p-7 text-center transition-colors focus-visible:ring-2"
              >
                {t('groups.details.panes.empty')}
              </Link>
            }
          />
        </div>
      ),
    },
    {
      id: 'events',
      label: t('groups.details.events.title'),
      content: <GroupEventsTab groupId={group.id} groupName={group.name} />,
    },
    {
      id: 'explore',
      label: t('groups.details.explore'),
      content: (
        <GroupExploreTab groupId={group.id} color={resolveChartColor(group.color).cssVar} />
      ),
    },
    { id: 'settings', label: t('groups.details.settings') },
  ];

  const requestedTab = searchParams.get('tab');
  const activeTab =
    requestedTab === 'events' || requestedTab === 'explore' ? requestedTab : 'overview';

  const handleTabChange = (value: string) => {
    if (value === 'settings') {
      navigate(`/group/${id}/settings`);
      return;
    }
    const next = new URLSearchParams(searchParams);
    next.delete('pane');
    if (value === 'overview') next.delete('tab');
    else next.set('tab', value);
    setSearchParams(next, { replace: true });
  };

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <span
          aria-hidden="true"
          className={`flex size-9 shrink-0 items-center justify-center rounded-md ${resolveChartColor(group.color).tileTextClass}`}
          style={{ backgroundColor: resolveChartColor(group.color).cssVar }}
        >
          {groupIconNode(group.icon)}
        </span>
        <div className="min-w-[200px] flex-1">
          <h1 className="font-display text-text-primary text-2xl font-bold tracking-tight">
            {group.name}
          </h1>
          <p className="text-text-secondary text-sm">
            {t('groups.details.summary', {
              count: triggerCount,
              today: isLoadingTriggers ? '…' : hasUnavailable ? '—' : total24h.toLocaleString(),
            })}
          </p>
        </div>
        <p className="text-primary-text text-4xl leading-none font-bold tracking-tight tabular-nums">
          {group.totalEvents.toLocaleString()}
        </p>
      </div>

      <Tabs items={tabs} value={activeTab} onValueChange={handleTabChange} />
    </div>
  );
};
