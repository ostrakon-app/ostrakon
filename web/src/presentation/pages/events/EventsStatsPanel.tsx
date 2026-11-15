import React from 'react';
import { useTranslation } from 'react-i18next';
import { BucketResponse } from '@/domain/entities/Stats';
import { formatBucketLabel } from '@/domain/models/statsModel';
import { Bars, Skeleton, TimeRangeSelector } from '@/presentation/components/ui';
import { TimeRange } from '@/shared/constants/config';
import { CustomDateRange } from '@/shared/types/dateRange';
import { StatsInterval } from './eventsExplorerModel';

interface EventsStatsPanelProps {
  total: number;
  buckets: BucketResponse[];
  isLoading: boolean;
  timeRange: TimeRange;
  onTimeRangeChange: (range: TimeRange) => void;
  customRange: CustomDateRange | null;
  onCustomRangeChange: (range: CustomDateRange) => void;
  interval: StatsInterval;
  intervals: StatsInterval[];
  onIntervalChange: (interval: StatsInterval) => void;
}

export const EventsStatsPanel: React.FC<EventsStatsPanelProps> = ({
  total,
  buckets,
  isLoading,
  timeRange,
  onTimeRangeChange,
  customRange,
  onCustomRangeChange,
  interval,
  intervals,
  onIntervalChange,
}) => {
  const { t } = useTranslation('events');

  const chartData = buckets.map((bucket) => ({
    label: formatBucketLabel(bucket.time, timeRange),
    value: bucket.count,
  }));

  return (
    <section className="border-border bg-surface flex flex-col gap-3 rounded-lg border p-4">
      <div className="flex flex-wrap items-center gap-3">
        <div className="min-w-[160px] flex-1">
          <h2 className="text-text-muted text-xs font-medium tracking-widest uppercase">
            {t('stats.title')}
          </h2>
          <div className="text-text-primary text-2xl font-bold tracking-tight">
            {isLoading ? (
              <Skeleton className="h-7 w-24" />
            ) : (
              <span className="tabular-nums">{total.toLocaleString()}</span>
            )}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <label htmlFor="events-interval" className="text-text-muted text-xs">
            {t('stats.interval')}
          </label>
          <select
            id="events-interval"
            value={interval}
            onChange={(event) => onIntervalChange(event.target.value as StatsInterval)}
            className="border-border bg-background text-text-primary focus-visible:ring-primary rounded-md border px-2 py-1.5 font-mono text-xs outline-none focus-visible:ring-2"
          >
            {intervals.map((value) => (
              <option key={value} value={value}>
                {value}
              </option>
            ))}
          </select>
          <TimeRangeSelector
            value={timeRange}
            onChange={onTimeRangeChange}
            customRange={customRange}
            onCustomRangeChange={onCustomRangeChange}
          />
        </div>
      </div>
      {isLoading ? (
        <Skeleton className="h-[120px] w-full" />
      ) : chartData.length === 0 ? (
        <p className="text-text-muted text-xs">{t('stats.empty')}</p>
      ) : (
        <Bars data={chartData} height={120} />
      )}
    </section>
  );
};
