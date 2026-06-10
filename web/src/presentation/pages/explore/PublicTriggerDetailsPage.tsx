import { AlertCircle, Loader2, ChevronLeft, Zap, PlusCircle, Radio } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams, useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { SSEConnectionState } from '../../../domain/entities/SSEEvent';
import { formatBucketLabel } from '../../../domain/models/statsModel';
import { TIME_RANGE_TO_INTERVAL, TIME_RANGE_TO_FROM, TimeRange, ChartType } from '../../../shared/constants/config';
import { CustomDateRange, calculateCustomInterval, formatDateForApi } from '../../../shared/types/dateRange';
import { StatsChart } from '../../components/features/StatsChart';
import { Button } from '../../components/ui/Button';
import { ChartTypeToggle } from '../../components/ui/ChartTypeToggle';
import { LiveStatusBubble } from '../../components/ui/LiveStatusBubble';
import { TimeRangeSelector } from '../../components/ui/TimeRangeSelector';
import { usePublicTrigger, usePublicTriggerStats, useCreatePublicEvent } from '../../hooks/usePublicTriggers';
import { useSSEPublicTriggerEvents } from '../../hooks/useSSE';
import { useAuthStore } from '../../stores/authStore';

export const PublicTriggerDetailsPage: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { t } = useTranslation('common');
  const accessToken = useAuthStore((state) => state.accessToken);
  const tokenExpiry = useAuthStore((state) => state.tokenExpiry);
  const isInAppShell = !!accessToken && !!tokenExpiry && Date.now() < tokenExpiry;
  const { format: formatDate } = useDateFormatter();
  const [timeRange, setTimeRange] = useState<TimeRange>('24h');
  const [chartType, setChartType] = useState<ChartType>('bar');
  const [customDateRange, setCustomDateRange] = useState<CustomDateRange | null>(null);

  const getStatsParams = () => {
    if (timeRange === 'custom' && customDateRange) {
      return {
        from: formatDateForApi(customDateRange.from),
        interval: calculateCustomInterval(customDateRange.from, customDateRange.to),
      };
    }
    return {
      interval: TIME_RANGE_TO_INTERVAL[timeRange as Exclude<TimeRange, 'custom'>],
      from: TIME_RANGE_TO_FROM[timeRange as Exclude<TimeRange, 'custom'>],
    };
  };

  const { data: trigger, isLoading: triggerLoading } = usePublicTrigger(id || '');
  const { data: stats, isLoading: statsLoading } = usePublicTriggerStats(id || '', getStatsParams());
  const createEventMutation = useCreatePublicEvent();
  const { connectionState, lastHeartbeat } = useSSEPublicTriggerEvents(id);

  const isLive = connectionState === SSEConnectionState.CONNECTED;

  const chartData = stats?.buckets?.map((bucket) => ({
    bucket: bucket.time,
    count: bucket.count,
  })) || [];

  const totalCount = stats?.total || 0;

  const handleFireEvent = async () => {
    if (!id) return;
    try {
      await createEventMutation.mutateAsync({ triggerId: id });
      toast.success(t('explore.eventFired'));
    } catch {
      toast.error(t('explore.eventFireFailed'));
    }
  };

  const handleBack = () => navigate(-1);
  const formatBucket = (bucket: string) => formatBucketLabel(bucket, timeRange);

  if (!trigger && !triggerLoading) {
    return (
      <div className="bg-background min-h-screen flex flex-col items-center justify-center gap-4">
        <AlertCircle className="w-8 h-8 text-text-muted" />
        <p className="text-text-secondary">{t('explore.triggerNotFound')}</p>
        <Button variant="ghost" onClick={handleBack}>{t('explore.goBack')}</Button>
      </div>
    );
  }

  if (!trigger) {
    return (
      <div className="bg-background min-h-screen flex items-center justify-center">
        <Loader2 className="w-8 h-8 animate-spin text-text-secondary" />
      </div>
    );
  }

  // Trigger color as CSS variable for the chart stroke
  const triggerColor = trigger.color || 'var(--color-primary)';

  return (
    <div className={`bg-background flex flex-col ${isInAppShell ? '-mx-6 -mt-6' : 'min-h-screen'}`}>

      {/* ── Sticky header ── */}
      <header className="sticky top-0 z-10 flex items-center bg-background/95 backdrop-blur-sm border-b border-border px-4 py-3">
        <button
          onClick={handleBack}
          className="flex size-10 items-center justify-start text-text-secondary hover:text-text-primary transition-colors shrink-0"
        >
          <ChevronLeft className="w-5 h-5" />
        </button>
        <div className="flex-1 flex items-center justify-center gap-2">
          <h1 className="text-text-primary font-bold text-base leading-tight">{trigger.name}</h1>
          {trigger.allowPublicEvents ? (
            <span className="px-2 py-0.5 rounded-full text-xs font-semibold bg-success/15 text-success">
              {t('explore.open')}
            </span>
          ) : (
            <span className="px-2 py-0.5 rounded-full text-xs font-semibold bg-surface-hover text-text-muted">
              {t('explore.private')}
            </span>
          )}
        </div>
        <div className="w-10 shrink-0" />
      </header>

      {/* ── Content ── */}
      <div className="flex-1 flex flex-col gap-5 px-4 pt-8 pb-8 max-w-2xl mx-auto w-full">

        {/* Hero */}
        <div className="flex flex-col items-center gap-3 pb-2">
          <div
            className="flex h-[72px] w-[72px] items-center justify-center rounded-2xl shadow-lg"
            style={{ background: `linear-gradient(135deg, ${triggerColor}cc 0%, ${triggerColor} 100%)` }}
          >
            <Zap className="w-9 h-9 text-white" />
          </div>
          {trigger.description && (
            <p className="text-text-secondary text-sm text-center max-w-sm leading-relaxed">
              {trigger.description}
            </p>
          )}
        </div>

        {/* ── Stats row ── */}
        <div className="grid grid-cols-3 gap-3">
          {/* All-time */}
          <div className="rounded-xl bg-surface border border-border p-4 flex flex-col gap-1">
            <p className="text-text-muted text-[10px] font-semibold uppercase tracking-widest">
              {t('explore.allTime')}
            </p>
            <p className="text-text-primary text-2xl font-bold leading-tight tabular-nums">
              {triggerLoading ? '—' : trigger.totalEvents.toLocaleString()}
            </p>
          </div>

          {/* Period */}
          <div className="rounded-xl bg-surface border border-border p-4 flex flex-col gap-1">
            <p className="text-text-muted text-[10px] font-semibold uppercase tracking-widest">
              {timeRange === 'custom' ? t('explore.custom') : timeRange.toUpperCase()}
            </p>
            <p className="text-text-primary text-2xl font-bold leading-tight tabular-nums">
              {statsLoading ? '—' : totalCount.toLocaleString()}
            </p>
          </div>

          {/* Live */}
          <div className="rounded-xl bg-surface border border-border p-4 flex flex-col gap-1">
            <div className="flex items-center gap-1.5">
              {isLive && (
                <span className="relative flex size-2">
                  <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-success opacity-75" />
                  <span className="relative inline-flex rounded-full size-2 bg-success" />
                </span>
              )}
              <p className="text-text-muted text-[10px] font-semibold uppercase tracking-widest">
                {t('explore.live')}
              </p>
            </div>
            <p className={`text-2xl font-bold leading-tight ${isLive ? 'text-success' : 'text-text-muted'}`}>
              {isLive ? t('explore.on') : t('explore.off')}
            </p>
          </div>
        </div>

        {/* ── Fire Event ── */}
        {trigger.allowPublicEvents && (
          <button
            onClick={handleFireEvent}
            disabled={createEventMutation.isPending}
            className="w-full flex items-center justify-center gap-2.5 rounded-xl bg-primary hover:bg-primary/90 active:scale-[0.98] text-white font-semibold text-sm h-13 py-3.5 transition-all disabled:opacity-60 disabled:cursor-not-allowed"
          >
            {createEventMutation.isPending ? (
              <Loader2 className="w-5 h-5 animate-spin" />
            ) : (
              <PlusCircle className="w-5 h-5" />
            )}
            {t('explore.fireEvent')}
          </button>
        )}

        {/* ── Chart card ── */}
        <div className="rounded-xl bg-surface border border-border overflow-hidden">
          <div className="flex items-center justify-between px-5 pt-5 pb-3 gap-3">
            <p className="text-text-primary font-semibold text-sm">
              {t('explore.eventsWithRange', { range: timeRange === 'custom' ? t('explore.custom') : timeRange })}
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

          <div className="px-5 pb-5">
            <StatsChart
              data={chartData}
              chartType={chartType}
              strokeColor={triggerColor}
              isLoading={statsLoading}
              formatBucket={formatBucket}
              formatDate={formatDate}
            />
          </div>
        </div>

        {/* ── Info ── */}
        <div className="flex items-center justify-center gap-2 py-1">
          <Radio className="w-3.5 h-3.5 text-text-muted shrink-0" />
          <p className="text-text-muted text-xs text-center">
            {trigger.allowPublicEvents
              ? t('explore.publicTriggerInfo')
              : t('explore.publicTriggerInfoViewOnly')}
          </p>
        </div>
      </div>

      <LiveStatusBubble state={connectionState} lastHeartbeat={lastHeartbeat} />
    </div>
  );
};
