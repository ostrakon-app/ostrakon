import { Check, Copy, Hash, Layers, Zap } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { TriggerWithStats } from '@/domain/entities/Trigger';
import { StatsChart } from '@/presentation/components/features/StatsChart';
import { ChartTypeToggle } from '@/presentation/components/ui/ChartTypeToggle';
import { KpiCard } from '@/presentation/components/ui/KpiCard';
import { TimeRangeSelector } from '@/presentation/components/ui/TimeRangeSelector';
import { ChartType, TimeRange } from '@/shared/constants/config';
import { CustomDateRange } from '@/shared/types/dateRange';

interface TriggerOverviewTabProps {
  trigger: TriggerWithStats;
  isLoading: boolean;
  totalCount: number;
  timeRange: TimeRange;
  onTimeRangeChange: (range: TimeRange) => void;
  chartType: ChartType;
  onChartTypeChange: (type: ChartType) => void;
  customDateRange: CustomDateRange | null;
  onCustomDateRangeChange: (range: CustomDateRange) => void;
  formatBucket: (bucket: string) => string;
  formatDate: (input: string | Date) => string;
}

export const TriggerOverviewTab: React.FC<TriggerOverviewTabProps> = ({
  trigger,
  isLoading,
  totalCount,
  timeRange,
  onTimeRangeChange,
  chartType,
  onChartTypeChange,
  customDateRange,
  onCustomDateRangeChange,
  formatBucket,
  formatDate,
}) => {
  const { t } = useTranslation('triggers');
  const [copied, setCopied] = useState(false);

  const chartData =
    trigger.buckets?.map((bucket) => ({ bucket: bucket.time, count: bucket.count })) ?? [];

  const handleCopyId = () => {
    void navigator.clipboard.writeText(trigger.id);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <KpiCard
          label={t('overview.kpi.allTime')}
          value={isLoading ? '…' : trigger.totalEvents.toLocaleString()}
          icon={<Zap className="size-4" />}
        />
        <KpiCard
          label={t('overview.kpi.range')}
          value={isLoading ? '…' : totalCount.toLocaleString()}
          sub={t('overview.kpi.rangeSub', { range: timeRange })}
          icon={<Hash className="size-4" />}
        />
        <KpiCard
          label={t('overview.kpi.maxBatch')}
          value={
            trigger.eventMode === 'click'
              ? t('overview.kpi.notApplicable')
              : (trigger.maxBatchSize ?? t('overview.kpi.defaultBatch'))
          }
          sub={t(`create.eventMode.${trigger.eventMode}`)}
          icon={<Layers className="size-4" />}
        />
        <KpiCard
          label={t('overview.kpi.triggerId')}
          value={
            <span className="flex items-center gap-2 font-mono text-base">
              <span className="truncate">{`${trigger.id.slice(0, 8)}…${trigger.id.slice(-4)}`}</span>
              <button
                type="button"
                onClick={handleCopyId}
                title={t('overview.kpi.copyId')}
                aria-label={t('overview.kpi.copyId')}
                className="rounded p-0.5 text-text-muted outline-none transition-colors hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary"
              >
                {copied ? <Check className="size-3.5 text-success" /> : <Copy className="size-3.5" />}
              </button>
            </span>
          }
        />
      </div>

      <section className="rounded-xl border border-border bg-surface p-4">
        <div className="mb-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <h2 className="text-sm font-semibold text-text-primary">{t('overview.chart.title')}</h2>
            <p className="text-xs text-text-muted">
              {t('overview.chart.subtitle', { range: timeRange })}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <TimeRangeSelector
              value={timeRange}
              onChange={onTimeRangeChange}
              customRange={customDateRange}
              onCustomRangeChange={onCustomDateRangeChange}
            />
            <ChartTypeToggle value={chartType} onChange={onChartTypeChange} />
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
      </section>
    </div>
  );
};
