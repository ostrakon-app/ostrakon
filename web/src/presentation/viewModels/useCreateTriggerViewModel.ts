import { useState, useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { EventMode } from '../../domain/entities/Trigger';
import { AVAILABLE_COLORS, EVENT_MODES, MAX_BATCH_SIZE_MIN, MAX_BATCH_SIZE_MAX } from '../../shared/constants/config';
import { isPublicTriggersDisabledError } from '../../shared/utils/apiErrors';
import { resolveChartColor } from '../../shared/utils/chartColor';
import { useCreateWorkspace } from '../hooks/useCreateWorkspace';
import { useCreateTrigger } from '../hooks/useTriggers';

interface CreateTriggerViewModelOptions {
  onSuccess?: () => void;
  onCancel?: () => void;
}

export function useCreateTriggerViewModel(options: CreateTriggerViewModelOptions = {}) {
  const { onSuccess, onCancel } = options;
  const { t } = useTranslation('triggers');
  const createMutation = useCreateTrigger();
  const workspace = useCreateWorkspace();
  const resetWorkspace = workspace.reset;

  const [name, setName] = useState('');
  const [color, setColor] = useState<string>(AVAILABLE_COLORS[1].hex); // Default blue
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

  // Group
  const [groupId, setGroupId] = useState<string | undefined>();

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

    try {
      await createMutation.mutateAsync({
        name: name.trim(),
        color,
        description: description.trim() || undefined,
        tags: tags.length > 0 ? tags : undefined,
        visibility: isPublic ? 'public' : 'private',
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
        group_id: groupId,
        owner: workspace.owner,
      });
      onSuccess?.();
    } catch (err) {
      toast.error(
        isPublicTriggersDisabledError(err)
          ? t('create.visibility.disabledError')
          : t('create.error'),
      );
    }
  };

  // A group belongs to one workspace: picking another one drops the group.
  const handleWorkspaceChange = (id: string) => {
    workspace.setWorkspaceId(id);
    setGroupId(undefined);
  };

  const handleCancel = () => {
    onCancel?.();
  };

  const resetForm = useCallback(() => {
    setName('');
    setDescription('');
    setColor(AVAILABLE_COLORS[1].hex);
    setTags([]);
    setTagInput('');
    setIsPublicState(false);
    setAllowPublicEventsState(false);
    setHourlyLimit(undefined);
    setDailyLimit(undefined);
    setEventModeState('both');
    setMaxBatchSize('');
    setGroupId(undefined);
    resetWorkspace();
  }, [resetWorkspace]);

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
    resetForm,
    isLoading: createMutation.isPending,
    canSubmit: name.trim().length > 0 && isMaxBatchSizeValid,
    // New public trigger fields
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
    // Workspace the trigger is created in
    workspaceId: workspace.workspaceId,
    setWorkspaceId: handleWorkspaceChange,
    workspaceOptions: workspace.options,
    // Group
    groupId,
    setGroupId,
    isMaxBatchSizeValid,
    maxBatchSizeMin: MAX_BATCH_SIZE_MIN,
    maxBatchSizeMax: MAX_BATCH_SIZE_MAX,
  };
}
