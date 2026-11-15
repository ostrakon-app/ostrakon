import { useQueries } from '@tanstack/react-query';
import { Zap } from 'lucide-react';
import React, { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import type { TriggerWithStats } from '@/domain/entities/Trigger';
import { buildSlots } from '@/domain/models/chartSlots';
import { buildSparkline } from '@/domain/models/dashboardModel';
import { formatBucketLabel } from '@/domain/models/statsModel';
import { enrichTriggerWithStats } from '@/domain/models/triggerModel';
import { eventRepository } from '@/infrastructure/repositories';
import { EmptyState } from '@/presentation/components/features/EmptyState';
import { groupIconNode } from '@/presentation/components/features/groupIcons';
import { PinnedPanes } from '@/presentation/components/features/PinnedPanes';
import { StatsChart } from '@/presentation/components/features/StatsChart';
import { TriggerOwnerBadge } from '@/presentation/components/features/TriggerOwnerBadge';
import { ChartTypeToggle } from '@/presentation/components/ui/ChartTypeToggle';
import { NotFound } from '@/presentation/components/ui/NotFound';
import { Skeleton } from '@/presentation/components/ui/Skeleton';
import {
  DataTable,
  SparklineCell,
  type TableColumn,
  type TableRow,
} from '@/presentation/components/ui/Table';
import { Tabs, type TabItem } from '@/presentation/components/ui/Tabs';
import { useBatchedTriggerEvent } from '@/presentation/hooks/useBatchedTriggerEvent';
import { useGroup, useGroupStats, useGroupTriggers } from '@/presentation/hooks/useGroups';
import {
  ChartType,
  INTERVAL_MS,
  StatsInterval,
  TIME_RANGES,
  TIME_RANGE_TO_FROM,
  TIME_RANGE_TO_INTERVAL,
  TIME_RANGE_TO_MS,
  TimeRange,
  allowedIntervals,
  minIntervalForRange,
  resolveInterval,
} from '@/shared/constants/config';
import {
  CustomDateRange,
  formatDateForApi,
  formatDateForInput,
  parseDateFromInput,
} from '@/shared/types/dateRange';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { GroupEventsTab } from './GroupEventsTab';
import { GroupExploreTab } from './GroupExploreTab';

// Per-trigger stats power the 24h column and the 12h sparkline.
const TRIGGER_STATS = { from: 'now-24h', interval: '1h' };

const DAY_MS = 24 * 60 * 60 * 1000;

/** Default bucket width for a range, before the user picks one explicitly. */
const defaultIntervalFor = (
  range: TimeRange,
  customRange: CustomDateRange | null,
): StatsInterval => {
  if (range === 'custom') {
    return customRange ? minIntervalForRange('custom', customRange) : '1h';
  }
  return TIME_RANGE_TO_INTERVAL[range] as StatsInterval;
};

export const GroupDetailsPage: React.FC = () => {
  const { t } = useTranslation('triggers');
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const { format: formatDate } = useDateFormatter();
  const { trigger: fireTrigger } = useBatchedTriggerEvent(250);

  const [timeRange, setTimeRangeState] = useState<TimeRange>('24h');
  const [chartInterval, setChartInterval] = useState<StatsInterval>('1h');
  const [chartType, setChartType] = useState<ChartType>('bar');
  const [customDateRange, setCustomDateRangeState] = useState<CustomDateRange | null>(null);
  // Ticking clock so the moving edge of the window advances with the buckets.
  const [nowMs, setNowMs] = useState(() => Date.now());

  useEffect(() => {
    const timer = window.setInterval(() => setNowMs(Date.now()), 30_000);
    return () => window.clearInterval(timer);
  }, []);

  const minInterval = minIntervalForRange(timeRange, customDateRange);
  const intervalOptions = allowedIntervals(minInterval);
  const effectiveInterval = resolveInterval(chartInterval, minInterval);

  const statsParams =
    timeRange === 'custom' && customDateRange
      ? {
          from: formatDateForApi(customDateRange.from),
          to: formatDateForApi(customDateRange.to),
          interval: effectiveInterval,
        }
      : {
          from: TIME_RANGE_TO_FROM[timeRange as Exclude<TimeRange, 'custom'>],
          interval: effectiveInterval,
        };
  const { data: group, isLoading: isLoadingGroup } = useGroup(id ?? '');
  const { data: stats, isLoading: isLoadingStats } = useGroupStats(id ?? '', statsParams);
  const { data: groupTriggerList, isLoading: isLoadingGroupTriggers } = useGroupTriggers(id ?? '');

  const groupTriggers = useMemo(
    () => (groupTriggerList ?? []).filter((trigger) => trigger.groupId === id),
    [groupTriggerList, id],
  );

  // Fetch 24h stats for the group's triggers only, not every trigger in the account.
  const triggerStatsQueries = useQueries({
    queries: groupTriggers.map((trigger) => ({
      queryKey: ['group', id, 'trigger-stats', trigger.id, TRIGGER_STATS],
      queryFn: () => eventRepository.getStats(trigger.id, TRIGGER_STATS),
      enabled: !!id,
    })),
  });

  const triggers: TriggerWithStats[] = useMemo(
    () =>
      groupTriggers.map((trigger, index) =>
        enrichTriggerWithStats(trigger, triggerStatsQueries[index]?.data?.buckets ?? []),
      ),
    [groupTriggers, triggerStatsQueries],
  );

  const isLoadingTriggers =
    isLoadingGroupTriggers || triggerStatsQueries.some((query) => query.isLoading);

  // Align the moving edge to the bucket grid so the axis only moves when a new
  // bucket starts, and span the whole window (24 hourly slots for 24h/1h).
  const intervalMs = INTERVAL_MS[effectiveInterval];
  const isCustomWindow = timeRange === 'custom' && customDateRange !== null;
  const windowEnd = isCustomWindow
    ? customDateRange.to.getTime()
    : Math.floor(nowMs / intervalMs) * intervalMs;
  const windowStart = isCustomWindow
    ? customDateRange.from.getTime()
    : windowEnd - TIME_RANGE_TO_MS[timeRange as Exclude<TimeRange, 'custom'>] + intervalMs;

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
  const triggerCount = isLoadingGroupTriggers ? group.triggerCount : triggers.length;
  const formatBucket = (bucket: string) => formatBucketLabel(bucket, timeRange);
  const shareOf = (count: number) => (total24h > 0 ? Math.round((count / total24h) * 100) : 0);

  const rangeLabel = timeRange === 'custom' ? t('details.timeRanges.custom') : timeRange;
  const fromLabel =
    timeRange === 'custom' && customDateRange
      ? formatDateForInput(customDateRange.from)
      : TIME_RANGE_TO_FROM[timeRange as Exclude<TimeRange, 'custom'>];

  const setTimeRange = (range: TimeRange) => {
    setTimeRangeState(range);
    // Changing the window resets the bucket width to the range default; the
    // user can then widen it from the interval select.
    setChartInterval(defaultIntervalFor(range, customDateRange));
  };

  const setCustomDateRange = (range: CustomDateRange) => {
    setCustomDateRangeState(range);
    setChartInterval(defaultIntervalFor('custom', range));
  };

  const handleRangeChange = (value: TimeRange) => {
    if (value === 'custom') {
      setTimeRange('custom');
      if (!customDateRange) {
        const to = new Date();
        setCustomDateRange({ from: new Date(to.getTime() - 7 * DAY_MS), to });
      }
      return;
    }
    setTimeRange(value);
  };

  const updateCustomDate = (edge: 'from' | 'to', value: string) => {
    if (!customDateRange || !value) return;
    const date = parseDateFromInput(value);
    if (Number.isNaN(date.getTime())) return;
    const next =
      edge === 'from' ? { ...customDateRange, from: date } : { ...customDateRange, to: date };
    if (next.from > next.to) return;
    setCustomDateRange(next);
  };

  const selectClassName =
    'rounded-md border border-border bg-background px-2 py-1 font-mono text-xs text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary';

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
                backgroundColor: trigger.color ?? 'var(--color-primary)',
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
          color={trigger.strokeColor || 'var(--color-primary)'}
        />
      ),
      count24h: <span className="tabular-nums">{trigger.count.toLocaleString()}</span>,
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
          title={t('groups.details.table.fireTitle')}
          aria-label={t('groups.details.table.fireTitle', { name: trigger.name })}
          className="border-border text-primary hover:border-primary focus-visible:ring-primary inline-flex items-center gap-1 justify-self-end rounded-md border px-2 py-0.5 text-xs font-medium transition-colors outline-none focus-visible:ring-2"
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
          <section className="border-border bg-surface rounded-lg border p-4">
            <div className="mb-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <div>
                <h2 className="text-text-primary text-sm font-semibold">
                  {t('groups.details.chart.titlePer', { per: rangeLabel })}
                </h2>
                <p className="text-text-muted font-mono text-xs">
                  {t('groups.details.chart.params', {
                    from: fromLabel,
                    interval: effectiveInterval,
                  })}
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <select
                  value={timeRange}
                  onChange={(event) => handleRangeChange(event.target.value as TimeRange)}
                  title={t('groups.details.chart.range')}
                  aria-label={t('groups.details.chart.range')}
                  className={selectClassName}
                >
                  {TIME_RANGES.map((range) => (
                    <option key={range} value={range}>
                      {range === 'custom' ? t('details.timeRanges.custom') : range}
                    </option>
                  ))}
                </select>
                {timeRange === 'custom' && customDateRange && (
                  <div className="flex items-center gap-1.5">
                    <input
                      type="date"
                      value={formatDateForInput(customDateRange.from)}
                      onChange={(event) => updateCustomDate('from', event.target.value)}
                      aria-label={t('details.customRange.from')}
                      className={selectClassName}
                    />
                    <span className="text-text-muted">→</span>
                    <input
                      type="date"
                      value={formatDateForInput(customDateRange.to)}
                      onChange={(event) => updateCustomDate('to', event.target.value)}
                      aria-label={t('details.customRange.to')}
                      className={selectClassName}
                    />
                  </div>
                )}
                <select
                  value={effectiveInterval}
                  onChange={(event) => setChartInterval(event.target.value as StatsInterval)}
                  title={t('groups.details.chart.interval')}
                  aria-label={t('groups.details.chart.interval')}
                  className={selectClassName}
                >
                  {intervalOptions.map((option) => (
                    <option key={option} value={option}>
                      {option}
                    </option>
                  ))}
                </select>
                <ChartTypeToggle value={chartType} onChange={setChartType} />
              </div>
            </div>
            <StatsChart
              data={chartData}
              chartType={chartType}
              strokeColor={group.color || 'var(--color-primary)'}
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
            <DataTable
              columns={columns}
              rows={rows}
              rowKey={(row) => String(row.id)}
              onRowClick={(row) => navigate(`/trigger/${String(row.id)}`)}
            />
          )}

          <PinnedPanes
            filter={{ scopeType: 'group', scopeId: group.id }}
            showScopeBadge={false}
            header={
              <div className="flex flex-wrap items-baseline gap-2.5">
                <h2 className="text-text-primary text-sm font-semibold">
                  {t('groups.details.panes.title')}
                </h2>
                <span className="text-text-muted text-xs">
                  {t('groups.details.panes.subtitle')}
                </span>
                <div className="flex-1" />
                <Link
                  to={exploreHref}
                  className="text-primary hover:text-primary-hover focus-visible:ring-primary rounded text-xs transition-colors focus-visible:ring-2"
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
        <GroupExploreTab groupId={group.id} color={group.color || 'var(--color-primary)'} />
      ),
    },
    { id: 'settings', label: t('groups.details.settings') },
  ];

  const requestedTab = searchParams.get('tab');
  const activeTab = requestedTab === 'events' || requestedTab === 'explore' ? requestedTab : 'overview';

  const handleTabChange = (value: string) => {
    if (value === 'settings') {
      navigate(`/group/${id}/settings`);
      return;
    }
    const next = new URLSearchParams(searchParams);
    if (value === 'overview') next.delete('tab');
    else next.set('tab', value);
    setSearchParams(next, { replace: true });
  };

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <span
          aria-hidden="true"
          className="flex size-9 shrink-0 items-center justify-center rounded-md text-white"
          style={{ backgroundColor: group.color }}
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
              today: isLoadingTriggers ? '…' : total24h.toLocaleString(),
            })}
          </p>
        </div>
        <p className="text-primary text-4xl leading-none font-bold tracking-tight tabular-nums">
          {group.totalEvents.toLocaleString()}
        </p>
      </div>

      <Tabs items={tabs} value={activeTab} onValueChange={handleTabChange} />
    </div>
  );
};
