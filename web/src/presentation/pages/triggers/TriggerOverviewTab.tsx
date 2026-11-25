import { Check, Copy } from 'lucide-react';
import React, { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router-dom';
import { TriggerWithStats } from '@/domain/entities/Trigger';
import { buildSlots } from '@/domain/models/chartSlots';
import { pageRangeLabel, pageRangeWindow } from '@/domain/models/pageRange';
import { ChartControls } from '@/presentation/components/features/ChartControls';
import { PageRangePicker } from '@/presentation/components/features/PageRangePicker';
import { PinnedPanes } from '@/presentation/components/features/PinnedPanes';
import { StatsChart } from '@/presentation/components/features/StatsChart';
import { KpiCard } from '@/presentation/components/ui/KpiCard';
import type { ChartControlsState } from '@/presentation/hooks/useChartControls';
import { INTERVAL_MS, TIME_RANGE_TO_MS, TimeRange } from '@/shared/constants/config';
import { formatDateForInput } from '@/shared/types/dateRange';

interface TriggerOverviewTabProps {
  trigger: TriggerWithStats;
  isLoading: boolean;
  totalCount: number;
  controls: ChartControlsState;
  formatBucket: (bucket: string) => string;
  formatDate: (input: string | Date) => string;
}

export const TriggerOverviewTab: React.FC<TriggerOverviewTabProps> = ({
  trigger,
  isLoading,
  totalCount,
  controls,
  formatBucket,
  formatDate,
}) => {
  const { t } = useTranslation(['triggers', 'common']);
  const [copied, setCopied] = useState(false);
  // Ticking clock so the moving edge of the window advances with the buckets.
  const [nowMs, setNowMs] = useState(() => Date.now());
  useEffect(() => {
    const id = window.setInterval(() => setNowMs(Date.now()), 30_000);
    return () => window.clearInterval(id);
  }, []);

  const intervalMs = INTERVAL_MS[controls.interval];
  const customRange = controls.customRange;
  const isCustomWindow = controls.timeRange === 'custom' && customRange !== null;
  // Align the moving edge to the bucket grid so the axis only moves when a new
  // bucket starts, and span the whole window (24 hourly slots for 24h/1h).
  const windowEnd = isCustomWindow
    ? customRange.to.getTime()
    : Math.floor(nowMs / intervalMs) * intervalMs;
  const windowStart = isCustomWindow
    ? customRange.from.getTime()
    : windowEnd - TIME_RANGE_TO_MS[controls.timeRange as Exclude<TimeRange, 'custom'>] + intervalMs;

  // The stats endpoint only returns non-empty buckets; zero-fill the rest of
  // the window so a single event renders as one narrow bar at its slot.
  const chartData = useMemo(() => {
    const buckets = trigger.buckets ?? [];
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
  }, [trigger.buckets, windowStart, windowEnd, intervalMs]);

  const handleCopyId = () => {
    void navigator.clipboard.writeText(trigger.id);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  const rangeLabel =
    controls.timeRange === 'custom' ? t('chartControls.custom') : controls.timeRange;

  const fromLabel =
    controls.timeRange === 'custom' && controls.customRange
      ? formatDateForInput(controls.customRange.from)
      : controls.queryParams.from;

  const exploreHref = `/trigger/${trigger.id}?tab=explore`;

  return (
    <div className="flex flex-col gap-4">
      <PageRangePicker range={controls} />

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <KpiCard
          label={t('overview.kpi.allTime')}
          value={isLoading ? '…' : trigger.totalEvents.toLocaleString()}
        />
        <KpiCard
          label={t('overview.kpi.range')}
          value={isLoading ? '…' : totalCount.toLocaleString()}
          sub={t('overview.kpi.rangeSub', { range: controls.timeRange })}
        />
        <KpiCard
          label={t('overview.kpi.maxBatch')}
          value={
            trigger.eventMode === 'click'
              ? t('overview.kpi.notApplicable')
              : (trigger.maxBatchSize ?? t('overview.kpi.defaultBatch'))
          }
          sub={t(`create.eventMode.${trigger.eventMode}`)}
        />
        <KpiCard
          label={t('overview.kpi.triggerId')}
          value={
            <span className="flex items-center gap-2 font-mono">
              <span className="truncate">{`${trigger.id.slice(0, 8)}…${trigger.id.slice(-4)}`}</span>
              <button
                type="button"
                onClick={handleCopyId}
                title={t('overview.kpi.copyId')}
                aria-label={t('overview.kpi.copyId')}
                className="rounded p-0.5 text-text-secondary outline-none transition-colors hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary"
              >
                {copied ? <Check className="size-3.5 text-success" /> : <Copy className="size-3.5" />}
              </button>
            </span>
          }
        />
      </div>

      <section className="rounded-lg border border-border bg-surface p-4">
        <div className="mb-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <h2 className="text-sm font-semibold text-text-primary">
              {t('overview.chart.titleRange', { range: rangeLabel })}
            </h2>
            <p className="font-mono text-xs text-text-secondary">
              {t('overview.chart.params', { from: fromLabel, interval: controls.interval })}
            </p>
          </div>
          <ChartControls controls={controls} hideRange />
        </div>
        <StatsChart
          data={chartData}
          chartType={controls.chartType}
          strokeColor={trigger.strokeColor || 'var(--color-primary)'}
          isLoading={isLoading}
          formatBucket={formatBucket}
          formatDate={formatDate}
          height={150}
        />
      </section>

      <PinnedPanes
        filter={{ scopeType: 'trigger', scopeId: trigger.id }}
        showScopeBadge={false}
        pageWindow={pageRangeWindow(controls)}
        pageRangeLabel={pageRangeLabel(controls)}
        header={
          <div className="flex flex-wrap items-baseline gap-2.5">
            <h2 className="text-sm font-semibold text-text-primary">
              {t('overview.panes.title')}
            </h2>
            <span className="text-xs text-text-secondary">{t('overview.panes.subtitle')}</span>
            <div className="flex-1" />
            <Link
              to={exploreHref}
              className="rounded text-xs text-primary-text transition-colors hover:text-primary-hover focus-visible:ring-2 focus-visible:ring-primary"
            >
              {t('overview.panes.new')}
            </Link>
          </div>
        }
        emptyState={
          <Link
            to={exploreHref}
            className="block rounded-lg border border-dashed border-border-strong p-7 text-center text-text-secondary transition-colors hover:border-primary hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary"
          >
            {t('overview.panes.empty')}
          </Link>
        }
      />
    </div>
  );
};
