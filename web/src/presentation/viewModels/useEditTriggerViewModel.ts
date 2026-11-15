import { useState, useEffect, useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { EventMode } from '../../domain/entities/Trigger';
import { AVAILABLE_COLORS, EVENT_MODES, MAX_BATCH_SIZE_MIN, MAX_BATCH_SIZE_MAX } from '../../shared/constants/config';
import { useTrigger, useUpdateTrigger } from '../hooks/useTriggers';
import { isValidSlug } from '../pages/triggers/triggerUtils';

interface EditTriggerViewModelOptions {
  onSuccess?: () => void;
}

export function useEditTriggerViewModel(
  triggerId: string,
  options: EditTriggerViewModelOptions = {}
) {
  const { onSuccess } = options;
  const navigate = useNavigate();
  const { t } = useTranslation('triggers');
  const { data: trigger, isLoading: isFetching } = useTrigger(triggerId, '24h');
  const updateMutation = useUpdateTrigger();

  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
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

  // The trigger whose data the form currently holds. `/trigger/:id` keeps this
  // view model mounted across navigation and `useTrigger` keeps the previous
  // data while the next one loads, so tracking the id (not a boolean) is what
  // stops trigger A's values from being saved into trigger B.
  const [initializedTriggerId, setInitializedTriggerId] = useState<string | null>(null);

  const applyTrigger = useCallback((source: NonNullable<typeof trigger>) => {
    setName(source.name);
    setSlug(source.slug ?? '');
    setColor(source.color ?? AVAILABLE_COLORS[1].hex);
    setDescription(source.description || '');
    setTags(source.tags || []);
    setIsPublic(source.tags?.includes('public') || false);
    setAllowPublicEvents(source.allowPublicEvents || false);
    setHourlyLimit(source.publicQuota?.hourly_limit);
    setDailyLimit(source.publicQuota?.daily_limit);
    setEventMode(source.eventMode || 'both');
    setMaxBatchSize(source.maxBatchSize !== null ? source.maxBatchSize.toString() : '');
  }, []);

  // Pre-populate the form when the requested trigger's data loads. The id check
  // keeps the placeholder data of the previous trigger out of the form.
  useEffect(() => {
    if (trigger && trigger.id === triggerId && initializedTriggerId !== triggerId) {
      applyTrigger(trigger);
      setInitializedTriggerId(triggerId);
    }
  }, [trigger, triggerId, initializedTriggerId, applyTrigger]);

  const isInitialized = initializedTriggerId === triggerId;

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
    const trimmedSlug = slug.trim();

    try {
      await updateMutation.mutateAsync({
        id: triggerId,
        data: {
          name: name.trim(),
          // The API DTO uses **string: JSON null is indistinguishable from an
          // absent field, so an empty string is the only way to clear the slug.
          slug: trimmedSlug ? trimmedSlug : '',
          color,
          description: description.trim() || undefined,
          // Always send tags and allow_public_events so removing the "public"
          // tag or disabling public events is not silently ignored.
          tags,
          allow_public_events: allowPublicEvents,
          // An empty quota object resets both limits to "no limit"; omitting it
          // would leave the previous limits in place.
          public_quota: allowPublicEvents
            ? { hourly_limit: hourlyLimit, daily_limit: dailyLimit }
            : undefined,
          event_mode: eventMode,
          // The API DTO uses **int: JSON null is indistinguishable from an
          // absent field, so reset to the global default (100) when empty.
          max_batch_size: parsedMaxBatchSize ?? MAX_BATCH_SIZE_MAX,
        },
      });
      toast.success(t('settings.updateSuccess'));
      if (onSuccess) {
        onSuccess();
      } else {
        navigate(`/trigger/${triggerId}?tab=settings`);
      }
    } catch {
      toast.error(t('settings.updateError'));
    }
  };

  const handleCancel = () => {
    navigate(-1);
  };

  /** Restore the form to the last server state without leaving the page. */
  const reset = useCallback(() => {
    if (trigger) applyTrigger(trigger);
    setTagInput('');
  }, [trigger, applyTrigger]);

  const selectedColorStyles =
    AVAILABLE_COLORS.find((c) => c.hex === color)?.tailwind || AVAILABLE_COLORS[1].tailwind;

  // Validate maxBatchSize
  const isMaxBatchSizeValid = !maxBatchSize || (
    !isNaN(parseInt(maxBatchSize, 10)) &&
    parseInt(maxBatchSize, 10) >= MAX_BATCH_SIZE_MIN &&
    parseInt(maxBatchSize, 10) <= MAX_BATCH_SIZE_MAX
  );

  // An empty slug means "no public slug"; otherwise it must match the API rule.
  const isSlugValid = slug.trim().length === 0 || isValidSlug(slug.trim());

  return {
    name,
    setName,
    slug,
    setSlug,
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
    reset,
    isLoading: updateMutation.isPending,
    isFetching,
    canSubmit: name.trim().length > 0 && isInitialized && isMaxBatchSizeValid && isSlugValid,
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
    isSlugValid,
    maxBatchSizeMin: MAX_BATCH_SIZE_MIN,
    maxBatchSizeMax: MAX_BATCH_SIZE_MAX,
  };
}
