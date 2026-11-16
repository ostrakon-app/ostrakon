import { useState, useEffect, useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { EventMode } from '../../domain/entities/Trigger';
import { AVAILABLE_COLORS, EVENT_MODES, MAX_BATCH_SIZE_MIN, MAX_BATCH_SIZE_MAX } from '../../shared/constants/config';
import { ownerFilterFromWorkspace } from '../../shared/useCases/workspace';
import { useCreateTrigger } from '../hooks/useTriggers';
import { useWorkspaceStore } from '../stores/workspaceStore';

interface CreateTriggerViewModelOptions {
  onSuccess?: () => void;
  onCancel?: () => void;
}

export function useCreateTriggerViewModel(options: CreateTriggerViewModelOptions = {}) {
  const { onSuccess, onCancel } = options;
  const { t } = useTranslation('triggers');
  const createMutation = useCreateTrigger();
  const activeWorkspaceId = useWorkspaceStore((s) => s.activeWorkspaceId);

  const [name, setName] = useState('');
  const [color, setColor] = useState<string>(AVAILABLE_COLORS[1].hex); // Default blue
  const [description, setDescription] = useState('');
  const [tags, setTags] = useState<string[]>([]);
  const [tagInput, setTagInput] = useState('');

  // New public trigger fields
  const [isPublic, setIsPublic] = useState(false);
  const [allowPublicEvents, setAllowPublicEvents] = useState(false);
  const [hourlyLimit, setHourlyLimit] = useState<number | undefined>();
  const [dailyLimit, setDailyLimit] = useState<number | undefined>();

  // Event mode fields
  const [eventMode, setEventMode] = useState<EventMode>('both');
  const [maxBatchSize, setMaxBatchSize] = useState<string>('');

  // Group
  const [groupId, setGroupId] = useState<string | undefined>();

  // Sync isPublic with "public" tag and reset related fields
  useEffect(() => {
    if (isPublic) {
      // Add "public" tag if not present
      if (!tags.includes('public')) {
        setTags((prev) => [...prev, 'public']);
      }
    } else {
      // Remove "public" tag and reset related fields
      setTags((prev) => prev.filter((t) => t !== 'public'));
      setAllowPublicEvents(false);
      setHourlyLimit(undefined);
      setDailyLimit(undefined);
    }
  }, [isPublic]);

  // Reset quotas if allowPublicEvents becomes false
  useEffect(() => {
    if (!allowPublicEvents) {
      setHourlyLimit(undefined);
      setDailyLimit(undefined);
    }
  }, [allowPublicEvents]);

  // Reset maxBatchSize if eventMode is 'click'
  useEffect(() => {
    if (eventMode === 'click') {
      setMaxBatchSize('');
    }
  }, [eventMode]);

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
        owner: ownerFilterFromWorkspace(activeWorkspaceId),
      });
      onSuccess?.();
    } catch {
      toast.error(t('create.error'));
    }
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
    setIsPublic(false);
    setAllowPublicEvents(false);
    setHourlyLimit(undefined);
    setDailyLimit(undefined);
    setEventMode('both');
    setMaxBatchSize('');
    setGroupId(undefined);
  }, []);

  const selectedColorStyles = AVAILABLE_COLORS.find((c) => c.hex === color)?.tailwind ||
    AVAILABLE_COLORS[1].tailwind;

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
    // Group
    groupId,
    setGroupId,
    isMaxBatchSizeValid,
    maxBatchSizeMin: MAX_BATCH_SIZE_MIN,
    maxBatchSizeMax: MAX_BATCH_SIZE_MAX,
  };
}
