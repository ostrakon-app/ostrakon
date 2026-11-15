import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { formatBucketLabel } from '../../domain/models/statsModel';
import {
  ChartType,
  StatsInterval,
  TIME_RANGES,
  TIME_RANGE_TO_FROM,
  TIME_RANGE_TO_INTERVAL,
  TimeRange,
  allowedIntervals,
  minIntervalForRange,
  resolveInterval,
} from '../../shared/constants/config';
import {
  CustomDateRange,
  calculateCustomInterval,
  formatDateForApi,
} from '../../shared/types/dateRange';
import { useConfirm } from '../hooks/useConfirm';
import { useTrigger, useDeleteTrigger } from '../hooks/useTriggers';

/** Default bucket width for a range, before the user picks one explicitly. */
const defaultIntervalFor = (
  range: TimeRange,
  customRange: CustomDateRange | null,
): StatsInterval => {
  if (range === 'custom') {
    return customRange
      ? (calculateCustomInterval(customRange.from, customRange.to) as StatsInterval)
      : '1h';
  }
  return TIME_RANGE_TO_INTERVAL[range] as StatsInterval;
};

export function useTriggerDetailsViewModel(triggerId: string | undefined) {
  const navigate = useNavigate();
  const { t } = useTranslation('triggers');
  const { confirm } = useConfirm();
  const [timeRange, setTimeRangeState] = useState<TimeRange>('24h');
  const [chartInterval, setChartInterval] = useState<StatsInterval>('1h');
  const [chartType, setChartType] = useState<ChartType>('bar');
  const [customDateRange, setCustomDateRangeState] = useState<CustomDateRange | null>(null);

  const minInterval = minIntervalForRange(timeRange, customDateRange);
  const intervalOptions = allowedIntervals(minInterval);
  const effectiveInterval = resolveInterval(chartInterval, minInterval);

  const { data: trigger, isLoading, error } = useTrigger(
    triggerId || '',
    timeRange,
    customDateRange,
    effectiveInterval,
  );
  const deleteMutation = useDeleteTrigger();

  const totalCount = trigger?.count || 0;

  const chartFrom =
    timeRange === 'custom' && customDateRange
      ? formatDateForApi(customDateRange.from)
      : TIME_RANGE_TO_FROM[timeRange as Exclude<TimeRange, 'custom'>];

  // Changing the window resets the bucket width to the range default; the user
  // can then widen it from the interval select.
  const setTimeRange = (range: TimeRange) => {
    setTimeRangeState(range);
    setChartInterval(defaultIntervalFor(range, customDateRange));
  };

  const setCustomDateRange = (range: CustomDateRange) => {
    setCustomDateRangeState(range);
    setChartInterval(defaultIntervalFor('custom', range));
  };

  const handleDelete = async () => {
    if (!triggerId) return;

    const confirmed = await confirm({
      title: t('deleteConfirm.title'),
      message: t('deleteConfirm.message'),
      confirmText: t('deleteConfirm.confirmText'),
      cancelText: t('deleteConfirm.cancelText'),
      variant: 'danger',
    });

    if (confirmed) {
      try {
        await deleteMutation.mutateAsync(triggerId);
        navigate('/dashboard');
      } catch {
        toast.error(t('deleteConfirm.error'));
      }
    }
  };

  const handleBack = () => {
    navigate(-1);
  };

  const formatBucket = (bucket: string) => formatBucketLabel(bucket, timeRange);

  return {
    trigger,
    timeRange,
    setTimeRange,
    timeRanges: TIME_RANGES,
    chartFrom,
    chartInterval: effectiveInterval,
    setChartInterval,
    intervalOptions,
    chartType,
    setChartType,
    customDateRange,
    setCustomDateRange,
    isLoading,
    error,
    totalCount,
    handleDelete,
    handleBack,
    formatBucket,
    isDeleting: deleteMutation.isPending,
  };
}
