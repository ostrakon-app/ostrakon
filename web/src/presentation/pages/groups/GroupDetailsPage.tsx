import { ChevronRight, Folder, Settings } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams, useNavigate } from 'react-router-dom';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { formatBucketLabel } from '../../../domain/models/statsModel';
import { enrichTriggerWithStats } from '../../../domain/models/triggerModel';
import { ChartType, TimeRange, TIME_RANGE_TO_FROM, TIME_RANGE_TO_INTERVAL } from '../../../shared/constants/config';
import { CustomDateRange, calculateCustomInterval, formatDateForApi } from '../../../shared/types/dateRange';
import { EmptyState } from '../../components/features/EmptyState';
import { StatsCard } from '../../components/features/StatsCard';
import { StatsChart } from '../../components/features/StatsChart';
import { TriggerCard } from '../../components/features/TriggerCard';
import { ChartTypeToggle } from '../../components/ui/ChartTypeToggle';
import { TimeRangeSelector } from '../../components/ui/TimeRangeSelector';
import { useBatchedTriggerEvent } from '../../hooks/useBatchedTriggerEvent';
import { useGroup, useGroupTriggers, useGroupStats } from '../../hooks/useGroups';

export const GroupDetailsPage: React.FC = () => {
  const { t } = useTranslation('triggers');
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { format: formatDate } = useDateFormatter();
  const { trigger: triggerEvent } = useBatchedTriggerEvent(250);

  const [timeRange, setTimeRange] = useState<TimeRange>('24h');
  const [chartType, setChartType] = useState<ChartType>('bar');
  const [customDateRange, setCustomDateRange] = useState<CustomDateRange | null>(null);

  const statsParams = React.useMemo(() => {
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

  const { data: group, isLoading: isLoadingGroup } = useGroup(id || '');
  const { data: groupTriggers, isLoading: isLoadingTriggers } = useGroupTriggers(id || '');
  const { data: stats, isLoading: isLoadingStats } = useGroupStats(id || '', statsParams);

  const isLoading = isLoadingGroup || isLoadingTriggers;

  const chartData = stats?.buckets?.map((bucket) => ({
    bucket: bucket.time,
    count: bucket.count,
  })) || [];

  const formatBucket = (bucket: string) => formatBucketLabel(bucket, timeRange);

  if (!group && !isLoadingGroup) {
    return (
      <div className="flex items-center justify-center h-full p-10">
        <EmptyState
          title={t('groups.details.title')}
          description={t('groups.details.noTriggers')}
        />
      </div>
    );
  }

  if (!group) {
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
            onClick={() => navigate('/dashboard')}
            className="hover:text-text-primary transition-colors"
          >
            {t('details.breadcrumb.dashboard')}
          </button>
          <ChevronRight className="w-3.5 h-3.5" />
          <span className="text-text-secondary">{group.name}</span>
        </nav>
        <Button
          variant="outline"
          size="sm"
          onClick={() => navigate(`/group/${id}/settings`)}
          className="flex items-center gap-2"
        >
          <Settings className="w-4 h-4" />
          {t('groups.details.settings')}
        </Button>
      </div>

      {/* Page header */}
      <div className="flex flex-col gap-1">
        <div className="flex items-center gap-3">
          <span
            className="size-10 rounded-xl flex items-center justify-center shrink-0"
            style={{ backgroundColor: group.color }}
          >
            <Folder className="w-5 h-5 text-white" />
          </span>
          <h1 className="font-display text-2xl font-bold text-text-primary">
            {group.name}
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
          {isLoadingGroup ? '...' : group.totalEvents.toLocaleString()}
        </p>
      </div>

      {/* Stats row */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        <StatsCard
          label={t('details.allTimeEvents', 'All-time events')}
          value={isLoadingGroup ? '...' : group.totalEvents}
        />
        <StatsCard
          label={t('groups.card.triggers', { count: group.triggerCount })}
          value={isLoadingGroup ? '...' : group.triggerCount}
        />
      </div>

      {/* Chart */}
      <section>
        <h2 className="text-sm font-medium uppercase tracking-wider text-text-secondary mb-3 font-sans">
          {t('groups.details.stats')}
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
            strokeColor={group.color || 'var(--color-primary)'}
            isLoading={isLoadingStats}
            formatBucket={formatBucket}
            formatDate={formatDate}
          />
        </div>
      </section>

      {/* Triggers */}
      <section>
        <div className="flex items-center gap-3 mb-3">
          <h2 className="text-sm font-medium uppercase tracking-wider text-text-secondary font-sans">
            {t('groups.details.triggers')}
          </h2>
          {!isLoadingTriggers && groupTriggers && (
            <Badge variant="secondary" className="text-xs">
              {groupTriggers.length}
            </Badge>
          )}
        </div>

        {isLoading && (
          <p className="text-text-secondary text-center py-10 font-sans">
            {t('details.loading', 'Loading...')}
          </p>
        )}

        {!isLoading && groupTriggers && groupTriggers.length === 0 && (
          <div className="rounded-xl border border-border bg-surface p-6">
            <EmptyState
              title={t('groups.details.noTriggers')}
            />
          </div>
        )}

        {!isLoading && groupTriggers && groupTriggers.length > 0 && (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
            {groupTriggers.map((trigger) => {
              const enriched = enrichTriggerWithStats(trigger, []);
              return (
                <TriggerCard
                  key={trigger.id}
                  trigger={enriched}
                  variant="dashboard"
                  onTrigger={() => triggerEvent(trigger.id, undefined, trigger.eventMode)}
                />
              );
            })}
          </div>
        )}
      </section>

    </div>
  );
};
