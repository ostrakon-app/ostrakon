import { useState, useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { EventMode } from '../../domain/entities/Trigger';
import { AVAILABLE_COLORS, EVENT_MODES, MAX_BATCH_SIZE_MIN, MAX_BATCH_SIZE_MAX } from '../../shared/constants/config';
import { isPublicTriggersDisabledError, isSlugExistsError } from '../../shared/utils/apiErrors';
import { resolveChartColor } from '../../shared/utils/chartColor';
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

  // Visibility (private | public) and the public-only fields
  const [isPublic, setIsPublicState] = useState(false);
  const [allowPublicEvents, setAllowPublicEventsState] = useState(false);
  const [hourlyLimit, setHourlyLimit] = useState<number | undefined>();
  const [dailyLimit, setDailyLimit] = useState<number | undefined>();

  // Event mode fields
  const [eventMode, setEventModeState] = useState<EventMode>('both');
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
    // Same invariants as the setters below: public-only fields need a public
    // trigger, quotas need public events, and 'click' mode has no batch size.
    const publicEvents = source.visibility === 'public' && (source.allowPublicEvents || false);
    const mode = source.eventMode || 'both';
    setIsPublicState(source.visibility === 'public');
    setAllowPublicEventsState(publicEvents);
    setHourlyLimit(publicEvents ? source.publicQuota?.hourly_limit : undefined);
    setDailyLimit(publicEvents ? source.publicQuota?.daily_limit : undefined);
    setEventModeState(mode);
    setMaxBatchSize(
      mode !== 'click' && source.maxBatchSize !== null ? source.maxBatchSize.toString() : '',
    );
  }, []);

  // Pre-populate the form when the requested trigger's data loads. The id check
  // keeps the placeholder data of the previous trigger out of the form.
  // Adjusted during render rather than in an effect so the empty form is never
  // painted over the loaded trigger.
  if (trigger && trigger.id === triggerId && initializedTriggerId !== triggerId) {
    applyTrigger(trigger);
    setInitializedTriggerId(triggerId);
  }

  const isInitialized = initializedTriggerId === triggerId;

  // Going private resets the public-only fields
  const setIsPublic = (value: boolean) => {
    setIsPublicState(value);
    if (!value) {
      setAllowPublicEventsState(false);
      setHourlyLimit(undefined);
      setDailyLimit(undefined);
    }
  };

  // Disabling public events resets the quotas
  const setAllowPublicEvents = (value: boolean) => {
    setAllowPublicEventsState(value);
    if (!value) {
      setHourlyLimit(undefined);
      setDailyLimit(undefined);
    }
  };

  // The 'click' mode has no batch size
  const setEventMode = (value: EventMode) => {
    setEventModeState(value);
    if (value === 'click') {
      setMaxBatchSize('');
    }
  };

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
          tags,
          // Always send visibility and allow_public_events so going private or
          // disabling public events is not silently ignored.
          visibility: isPublic ? 'public' : 'private',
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
    } catch (err) {
      if (isPublicTriggersDisabledError(err)) {
        toast.error(t('settings.visibility.disabledError'));
      } else if (isSlugExistsError(err)) {
        toast.error(t('settings.general.slugTakenError'));
      } else {
        toast.error(t('settings.updateError'));
      }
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

  const selectedChartColor = resolveChartColor(color);
  const selectedColorStyles = {
    text: selectedChartColor.textClass,
    bg: selectedChartColor.bgClass,
    stroke: selectedChartColor.cssVar,
  };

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
