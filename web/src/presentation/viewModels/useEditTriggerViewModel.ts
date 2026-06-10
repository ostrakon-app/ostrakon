import { useState, useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { EventMode } from '../../domain/entities/Trigger';
import { AVAILABLE_COLORS, EVENT_MODES, MAX_BATCH_SIZE_MIN, MAX_BATCH_SIZE_MAX } from '../../shared/constants/config';
import { useTrigger, useUpdateTrigger } from '../hooks/useTriggers';

export function useEditTriggerViewModel(triggerId: string) {
  const navigate = useNavigate();
  const { t } = useTranslation('triggers');
  const { data: trigger, isLoading: isFetching } = useTrigger(triggerId, '24h');
  const updateMutation = useUpdateTrigger();

  const [name, setName] = useState('');
  const [color, setColor] = useState<string>(AVAILABLE_COLORS[1].hex);
  const [description, setDescription] = useState('');
  const [tags, setTags] = useState<string[]>([]);
  const [tagInput, setTagInput] = useState('');

  // Public trigger fields
  const [isPublic, setIsPublic] = useState(false);
  const [allowPublicEvents, setAllowPublicEvents] = useState(false);
  const [hourlyLimit, setHourlyLimit] = useState<number | undefined>();
  const [dailyLimit, setDailyLimit] = useState<number | undefined>();

  // Event mode fields
  const [eventMode, setEventMode] = useState<EventMode>('both');
  const [maxBatchSize, setMaxBatchSize] = useState<string>('');

  // Track if form has been initialized with trigger data
  const [isInitialized, setIsInitialized] = useState(false);

  // Pre-populate form when trigger data loads
  useEffect(() => {
    if (trigger && !isInitialized) {
      setName(trigger.name);
      setColor(trigger.color ?? AVAILABLE_COLORS[1].hex);
      setDescription(trigger.description || '');
      setTags(trigger.tags || []);
      setIsPublic(trigger.tags?.includes('public') || false);
      setAllowPublicEvents(trigger.allowPublicEvents || false);
      setEventMode(trigger.eventMode || 'both');
      setMaxBatchSize(trigger.maxBatchSize !== null ? trigger.maxBatchSize.toString() : '');
      setIsInitialized(true);
    }
  }, [trigger, isInitialized]);

  // Sync isPublic with "public" tag and reset related fields
  useEffect(() => {
    if (!isInitialized) return;

    if (isPublic) {
      if (!tags.includes('public')) {
        setTags((prev) => [...prev, 'public']);
      }
    } else {
      setTags((prev) => prev.filter((t) => t !== 'public'));
      setAllowPublicEvents(false);
      setHourlyLimit(undefined);
      setDailyLimit(undefined);
    }
  }, [isPublic, isInitialized]);

  // Reset quotas if allowPublicEvents becomes false
  useEffect(() => {
    if (!allowPublicEvents) {
      setHourlyLimit(undefined);
      setDailyLimit(undefined);
    }
  }, [allowPublicEvents]);

  // Reset maxBatchSize if eventMode is 'click'
  useEffect(() => {
    if (!isInitialized) return;
    if (eventMode === 'click') {
      setMaxBatchSize('');
    }
  }, [eventMode, isInitialized]);

  const handleAddTag = () => {
    const trimmed = tagInput.trim();
    if (trimmed && !tags.includes(trimmed)) {
      setTags([...tags, trimmed]);
      setTagInput('');
    }
  };

  const handleRemoveTag = (tag: string) => {
    setTags(tags.filter((t) => t !== tag));
  };

  const handleSubmit = async () => {
    if (!name.trim()) return;

    const parsedMaxBatchSize = maxBatchSize ? parseInt(maxBatchSize, 10) : null;

    try {
      await updateMutation.mutateAsync({
        id: triggerId,
        data: {
          name: name.trim(),
          color,
          description: description.trim() || undefined,
          tags: tags.length > 0 ? tags : undefined,
          allow_public_events: allowPublicEvents || undefined,
          public_quota:
            allowPublicEvents && (hourlyLimit || dailyLimit)
              ? {
                  hourly_limit: hourlyLimit,
                  daily_limit: dailyLimit,
                }
              : undefined,
          event_mode: eventMode,
          max_batch_size: parsedMaxBatchSize,
        },
      });
      toast.success(t('settings.updateSuccess'));
      navigate(`/trigger/${triggerId}`);
    } catch {
      toast.error(t('settings.updateError'));
    }
  };

  const handleCancel = () => {
    navigate(-1);
  };

  const selectedColorStyles =
    AVAILABLE_COLORS.find((c) => c.hex === color)?.tailwind || AVAILABLE_COLORS[1].tailwind;

  // Validate maxBatchSize
  const isMaxBatchSizeValid = !maxBatchSize || (
    !isNaN(parseInt(maxBatchSize, 10)) &&
    parseInt(maxBatchSize, 10) >= MAX_BATCH_SIZE_MIN &&
    parseInt(maxBatchSize, 10) <= MAX_BATCH_SIZE_MAX
  );

  return {
    name,
    setName,
    color,
    setColor,
    description,
    setDescription,
    tags,
    tagInput,
    setTagInput,
    handleAddTag,
    handleRemoveTag,
    availableColors: AVAILABLE_COLORS,
    selectedColorStyles,
    handleSubmit,
    handleCancel,
    isLoading: updateMutation.isPending,
    isFetching,
    canSubmit: name.trim().length > 0 && isInitialized && isMaxBatchSizeValid,
    isPublic,
    setIsPublic,
    allowPublicEvents,
    setAllowPublicEvents,
    hourlyLimit,
    setHourlyLimit,
    dailyLimit,
    setDailyLimit,
    // Event mode fields
    eventMode,
    setEventMode,
    maxBatchSize,
    setMaxBatchSize,
    eventModes: EVENT_MODES,
    isMaxBatchSizeValid,
    maxBatchSizeMin: MAX_BATCH_SIZE_MIN,
    maxBatchSizeMax: MAX_BATCH_SIZE_MAX,
  };
}
