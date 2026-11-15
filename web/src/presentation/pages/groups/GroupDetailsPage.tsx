import { useQueries } from '@tanstack/react-query';
import { Zap } from 'lucide-react';
import React, { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router-dom';
import type { TriggerWithStats } from '@/domain/entities/Trigger';
import { buildSparkline } from '@/domain/models/dashboardModel';
import { formatBucketLabel } from '@/domain/models/statsModel';
import { enrichTriggerWithStats } from '@/domain/models/triggerModel';
import { eventRepository } from '@/infrastructure/repositories';
import { EmptyState } from '@/presentation/components/features/EmptyState';
import { groupIconNode } from '@/presentation/components/features/groupIcons';
import { StatsChart } from '@/presentation/components/features/StatsChart';
import { Badge } from '@/presentation/components/ui/Badge';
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
import { TimeRangeSelector } from '@/presentation/components/ui/TimeRangeSelector';
import { useBatchedTriggerEvent } from '@/presentation/hooks/useBatchedTriggerEvent';
import { useGroup, useGroupStats, useGroupTriggers } from '@/presentation/hooks/useGroups';
import { useBreadcrumbStore } from '@/presentation/stores/breadcrumbStore';
import {
  ChartType,
  TimeRange,
  TIME_RANGE_TO_FROM,
  TIME_RANGE_TO_INTERVAL,
} from '@/shared/constants/config';
import {
  CustomDateRange,
  calculateCustomInterval,
  formatDateForApi,
} from '@/shared/types/dateRange';
import { useDateFormatter } from '@/shared/utils/dateFormatter';

// Per-trigger stats power the 24h column and the 12h sparkline.
const TRIGGER_STATS = { from: 'now-24h', interval: '1h' };

export const GroupDetailsPage: React.FC = () => {
  const { t } = useTranslation('triggers');
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { format: formatDate } = useDateFormatter();
  const { trigger: fireTrigger } = useBatchedTriggerEvent(250);
  const setBreadcrumbs = useBreadcrumbStore((state) => state.setItems);

  const [timeRange, setTimeRange] = useState<TimeRange>('24h');
  const [chartType, setChartType] = useState<ChartType>('bar');
  const [customDateRange, setCustomDateRange] = useState<CustomDateRange | null>(null);
  const [nowMs] = useState(() => Date.now());

  const statsParams = useMemo(() => {
    if (timeRange === 'custom' && customDateRange) {
      return {
        from: formatDateForApi(customDateRange.from),
        to: formatDateForApi(customDateRange.to),
        interval: calculateCustomInterval(customDateRange.from, customDateRange.to),
      };
    }
    return {
      from: TIME_RANGE_TO_FROM[timeRange as Exclude<TimeRange, 'custom'>],
      interval: TIME_RANGE_TO_INTERVAL[timeRange as Exclude<TimeRange, 'custom'>],
    };
  }, [timeRange, customDateRange]);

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

  useEffect(() => {
    if (group) {
      setBreadcrumbs([
        { label: t('details.breadcrumb.dashboard'), path: '/dashboard' },
        { label: group.name },
      ]);
    }
  }, [group, setBreadcrumbs, t]);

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
  const chartData =
    stats?.buckets?.map((bucket) => ({ bucket: bucket.time, count: bucket.count })) ?? [];
  const formatBucket = (bucket: string) => formatBucketLabel(bucket, timeRange);
  const shareOf = (count: number) => (total24h > 0 ? Math.round((count / total24h) * 100) : 0);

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
      trigger: <span className="text-text-primary font-mono text-xs">{trigger.name}</span>,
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

  const tabs: TabItem[] = [
    {
      id: 'overview',
      label: t('groups.details.overview'),
      content: (
        <div className="flex flex-col gap-4">
          <section className="border-border bg-surface rounded-xl border p-4">
            <div className="mb-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <div>
                <h2 className="text-text-primary text-sm font-semibold">
                  {t('groups.details.chart.title')}
                </h2>
                <p className="text-text-muted text-xs">{t('groups.details.chart.subtitle')}</p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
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
              strokeColor={group.color || 'var(--color-primary)'}
              isLoading={isLoadingStats}
              formatBucket={formatBucket}
              formatDate={formatDate}
            />
          </section>

          <section className="flex flex-col gap-3">
            <div className="flex items-center gap-2">
              <h2 className="text-text-primary text-sm font-semibold">
                {t('groups.details.triggers')}
              </h2>
              <Badge variant="neutral">{triggerCount}</Badge>
            </div>

            {isLoadingTriggers ? (
              <Skeleton className="h-40 w-full rounded-xl" />
            ) : triggers.length === 0 ? (
              <div className="border-border bg-surface rounded-xl border border-dashed px-5 py-10">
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
          </section>
        </div>
      ),
    },
    { id: 'settings', label: t('groups.details.settings') },
  ];

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <span
          aria-hidden="true"
          className="flex size-9 shrink-0 items-center justify-center rounded-lg text-white"
          style={{ backgroundColor: group.color }}
        >
          {groupIconNode(group.icon)}
        </span>
        <div className="min-w-[200px] flex-1">
          <h1 className="font-display text-text-primary text-xl font-bold tracking-tight">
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

      <Tabs
        items={tabs}
        value="overview"
        onValueChange={(value) => {
          if (value === 'settings') navigate(`/group/${id}/settings`);
        }}
      />
    </div>
  );
};
