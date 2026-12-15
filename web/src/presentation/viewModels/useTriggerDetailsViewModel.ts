import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { formatBucketLabel } from '../../domain/models/statsModel';
import { useChartControls } from '../hooks/useChartControls';
import { useConfirm } from '../hooks/useConfirm';
import { usePageRange } from '../hooks/usePageRange';
import { useTrigger, useDeleteTrigger } from '../hooks/useTriggers';

export function useTriggerDetailsViewModel(triggerId: string | undefined) {
  const navigate = useNavigate();
  const { t, i18n } = useTranslation('triggers');
  const { confirm } = useConfirm();
  const controls = useChartControls({ range: usePageRange() });

  const { data: trigger, isLoading, error } = useTrigger(
    triggerId || '',
    controls.timeRange,
    controls.customRange,
    controls.interval,
  );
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

  const formatBucket = (bucket: string) => formatBucketLabel(bucket, controls.timeRange, i18n.language);

  return {
    trigger,
    controls,
    isLoading,
    error,
    totalCount,
    handleDelete,
    handleBack,
    formatBucket,
    isDeleting: deleteMutation.isPending,
  };
}
