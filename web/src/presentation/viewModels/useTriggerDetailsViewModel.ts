import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { formatBucketLabel } from '../../domain/models/statsModel';
import { TimeRange, TIME_RANGES, ChartType } from '../../shared/constants/config';
import { CustomDateRange } from '../../shared/types/dateRange';
import { useConfirm } from '../hooks/useConfirm';
import { useTrigger, useDeleteTrigger } from '../hooks/useTriggers';

export function useTriggerDetailsViewModel(triggerId: string | undefined) {
  const navigate = useNavigate();
  const { t } = useTranslation('triggers');
  const { confirm } = useConfirm();
  const [timeRange, setTimeRange] = useState<TimeRange>('24h');
  const [chartType, setChartType] = useState<ChartType>('bar');
  const [customDateRange, setCustomDateRange] = useState<CustomDateRange | null>(null);

  const { data: trigger, isLoading, error } = useTrigger(triggerId || '', timeRange, customDateRange);
  const deleteMutation = useDeleteTrigger();

  const totalCount = trigger?.count || 0;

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
