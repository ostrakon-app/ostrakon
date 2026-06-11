import { X, Zap } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '../../components/ui/Button';
import { Collapsible } from '../../components/ui/Collapsible';
import { Toggle } from '../../components/ui/Toggle';
import { useGroups } from '../../hooks/useGroups';
import { CreateGroupModal } from '../../components/features/CreateGroupModal';
import { useCreateTriggerModalStore } from '../../stores/createTriggerModalStore';
import { useCreateTriggerViewModel } from '../../viewModels/useCreateTriggerViewModel';

export const CreateTriggerModal: React.FC = () => {
  const { t } = useTranslation('triggers');
  const { isOpen, close } = useCreateTriggerModalStore();

  const {
    name,
    setName,
    description,
    setDescription,
    color,
    setColor,
    tags,
    tagInput,
    setTagInput,
    availableColors,
    handleSubmit,
    handleCancel,
    handleAddTag,
    handleRemoveTag,
    resetForm,
    isLoading,
    canSubmit,
    isPublic,
    setIsPublic,
    allowPublicEvents,
    setAllowPublicEvents,
    hourlyLimit,
    setHourlyLimit,
    dailyLimit,
    setDailyLimit,
    eventMode,
    setEventMode,
    maxBatchSize,
    setMaxBatchSize,
    eventModes,
    isMaxBatchSizeValid,
    maxBatchSizeMin,
    maxBatchSizeMax,
    // Group
    groupId,
    setGroupId,
  } = useCreateTriggerViewModel({
    onSuccess: close,
    onCancel: close,
  });

  const { data: groups, isLoading: groupsLoading } = useGroups();
  const [isCreateGroupModalOpen, setIsCreateGroupModalOpen] = useState(false);

  // Reset form when modal opens
  useEffect(() => {
    if (isOpen) {
      resetForm();
    }
  }, [isOpen, resetForm]);

  useEffect(() => {
    if (!isOpen) return;

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        handleCancel();
      }
    };

    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [isOpen, handleCancel]);

  if (!isOpen) return null;

  const handleTagKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter' || e.key === ',') {
      e.preventDefault();
      handleAddTag();
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex flex-col justify-end sm:justify-center bg-black/80 backdrop-blur-sm p-0 sm:p-4"
      onClick={handleCancel}
    >
      <div
        className="flex flex-col w-full sm:max-w-2xl mx-auto bg-surface rounded-t-2xl sm:rounded-2xl border border-border shadow-2xl overflow-hidden max-h-[95vh]"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-modal="true"
      >
        {/* Header */}
        <div className="flex items-center gap-3 p-4 border-b border-border bg-background/60 backdrop-blur">
          <button
            onClick={handleCancel}
            className="flex items-center justify-center size-10 text-text-secondary hover:text-text-primary shrink-0 rounded-full hover:bg-white/10"
          >
            <X className="w-6 h-6" />
          </button>
          <h2 className="text-text-primary text-lg font-bold leading-tight text-center flex-1 -ml-9 pointer-events-none">
            {t('create.title')}
          </h2>
        </div>

        {/* Content */}
        <div className="flex-1 overflow-y-auto p-6 space-y-6 bg-gradient-to-b from-surface-hover/50 via-transparent to-transparent">
          <label className="flex flex-col">
            <p className="text-text-secondary text-sm font-medium leading-normal pb-2">{t('create.name')}</p>
            <input
              className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-12 placeholder:text-text-muted px-4 text-base"
              placeholder={t('create.namePlaceholder')}
              autoFocus
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>

          <label className="flex flex-col">
            <p className="text-text-secondary text-sm font-medium leading-normal pb-2">{t('create.description')}</p>
            <input
              className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-12 placeholder:text-text-muted px-4 text-base"
              placeholder={t('create.descriptionPlaceholder')}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </label>

          <div>
            <p className="text-text-secondary text-sm font-normal leading-normal pb-3">{t('create.color')}</p>
            <div className="flex flex-wrap gap-4">
              {availableColors.map((c) => (
                <label key={c.hex} className="size-10 rounded-full cursor-pointer relative group">
                  <input
                    className="peer sr-only"
                    name="color-identifier"
                    type="radio"
                    value={c.hex}
                    checked={color === c.hex}
                    onChange={() => setColor(c.hex)}
                  />
                  <div
                    className="absolute inset-0 rounded-full ring-2 ring-transparent ring-offset-2 ring-offset-surface peer-checked:ring-primary transition-all"
                    style={{ backgroundColor: c.hex }}
                  ></div>
                </label>
              ))}
            </div>
          </div>

          {/* Tags */}
          <div>
            <p className="text-text-secondary text-sm font-medium leading-normal pb-2">{t('create.tags')}</p>
            <div className="flex flex-wrap gap-2 mb-2">
              {tags.filter((tag) => tag !== 'public').map((tag) => (
                <span
                  key={tag}
                  className="inline-flex items-center gap-1 px-2 py-1 bg-surface-hover text-text-secondary text-xs rounded-full"
                >
                  {tag}
                  <button
                    type="button"
                    onClick={() => handleRemoveTag(tag)}
                    className="hover:text-text-primary"
                  >
                    <X className="w-4 h-4" />
                  </button>
                </span>
              ))}
            </div>
            <input
              className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-10 placeholder:text-text-muted px-4 text-sm"
              placeholder={t('create.tagsPlaceholder')}
              value={tagInput}
              onChange={(e) => setTagInput(e.target.value)}
              onKeyDown={handleTagKeyDown}
              onBlur={handleAddTag}
            />
          </div>

          {/* Group */}
          <label className="flex flex-col gap-2">
            <p className="text-text-secondary text-sm font-medium leading-normal">{t('create.group')}</p>
            <div className="relative">
              <select
                className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-12 placeholder:text-text-secondary px-4 text-base appearance-none cursor-pointer disabled:opacity-50"
                value={groupId ?? ''}
                onChange={(e) => {
                  const val = e.target.value;
                  if (val === '__create__') {
                    setIsCreateGroupModalOpen(true);
                  } else {
                    setGroupId(val || undefined);
                  }
                }}
                disabled={groupsLoading}
              >
                <option value="">—</option>
                {groups?.map((g) => (
                  <option key={g.id} value={g.id}>
                    {g.name}
                  </option>
                ))}
                <option value="__create__">+ {t('groups.create.createNew')}</option>
              </select>
              {groupId && groups && (
                <span
                  className="absolute right-3 top-1/2 -translate-y-1/2 size-3 rounded-full pointer-events-none"
                  style={{
                    backgroundColor:
                      groups.find((g) => g.id === groupId)?.color ?? 'transparent',
                  }}
                />
              )}
            </div>
          </label>

          <CreateGroupModal
            isOpen={isCreateGroupModalOpen}
            onClose={() => setIsCreateGroupModalOpen(false)}
            onSuccess={(group) => {
              setGroupId(group.id);
              setIsCreateGroupModalOpen(false);
            }}
          />

          {/* Visibility Settings */}
          <div className="space-y-4">
            <p className="text-text-secondary text-sm font-medium leading-normal">{t('create.visibility.title')}</p>

            {/* Toggle: Make Public */}
            <div className="flex items-center justify-between">
              <div>
                <p className="text-text-primary text-sm">{t('create.visibility.makePublic')}</p>
                <p className="text-text-muted text-xs">{t('create.visibility.makePublicDesc')}</p>
              </div>
              <Toggle checked={isPublic} onChange={setIsPublic} />
            </div>

            {/* Toggle: Allow Public Events (only visible if isPublic) */}
            {isPublic && (
              <div className="flex items-center justify-between">
                <div>
                  <p className="text-text-primary text-sm">{t('create.visibility.allowPublicEvents')}</p>
                  <p className="text-text-muted text-xs">{t('create.visibility.allowPublicEventsDesc')}</p>
                </div>
                <Toggle checked={allowPublicEvents} onChange={setAllowPublicEvents} />
              </div>
            )}

            {/* Collapsible: Rate Limits (only visible if allowPublicEvents) */}
            {allowPublicEvents && (
              <Collapsible title={t('create.rateLimits.title')}>
                <div className="space-y-3">
                  <label className="flex flex-col">
                    <p className="text-text-muted text-xs mb-1">{t('create.rateLimits.hourly')}</p>
                    <input
                      type="number"
                      min="0"
                      placeholder="e.g. 100"
                      value={hourlyLimit ?? ''}
                      onChange={(e) => setHourlyLimit(e.target.value ? parseInt(e.target.value, 10) : undefined)}
                      className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-10 placeholder:text-text-muted px-4 text-sm"
                    />
                  </label>
                  <label className="flex flex-col">
                    <p className="text-text-muted text-xs mb-1">{t('create.rateLimits.daily')}</p>
                    <input
                      type="number"
                      min="0"
                      placeholder="e.g. 1000"
                      value={dailyLimit ?? ''}
                      onChange={(e) => setDailyLimit(e.target.value ? parseInt(e.target.value, 10) : undefined)}
                      className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-10 placeholder:text-text-muted px-4 text-sm"
                    />
                  </label>
                </div>
              </Collapsible>
            )}
          </div>

          {/* Event Mode Settings */}
          <div className="space-y-4">
            <p className="text-text-secondary text-sm font-medium leading-normal">{t('create.eventMode.title')}</p>

            {/* Event Mode Selector */}
            <div className="flex flex-wrap gap-2">
              {eventModes.map((mode) => (
                <button
                  key={mode.value}
                  type="button"
                  onClick={() => setEventMode(mode.value)}
                  className={`flex items-center gap-2 px-3 py-2 rounded-lg border transition-all ${
                    eventMode === mode.value
                      ? 'border-primary bg-primary/10 text-primary'
                      : 'border-border bg-background text-text-secondary hover:border-border-hover'
                  }`}
                >
                  {mode.icon}
                  <span className="text-sm">{t(`create.eventMode.${mode.value}`)}</span>
                </button>
              ))}
            </div>

            {/* Max Batch Size (only visible if mode allows batch) */}
            {eventMode !== 'click' && (
              <label className="flex flex-col">
                <p className="text-text-muted text-xs mb-1">
                  {t('create.eventMode.maxBatchSize', { min: maxBatchSizeMin, max: maxBatchSizeMax })}
                </p>
                <input
                  type="number"
                  min={maxBatchSizeMin}
                  max={maxBatchSizeMax}
                  placeholder={t('create.eventMode.maxBatchSizePlaceholder')}
                  value={maxBatchSize}
                  onChange={(e: React.ChangeEvent<HTMLInputElement>) => setMaxBatchSize(e.target.value)}
                  className={`flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 border bg-background h-10 placeholder:text-text-muted px-4 text-sm ${
                    isMaxBatchSizeValid
                      ? 'border-border focus:ring-primary'
                      : 'border-error focus:ring-error'
                  }`}
                />
                {!isMaxBatchSizeValid && (
                  <p className="text-error text-xs mt-1">
                    {t('create.eventMode.maxBatchSizeError', { min: maxBatchSizeMin, max: maxBatchSizeMax })}
                  </p>
                )}
              </label>
            )}
          </div>

          {/* Preview */}
          <div className="space-y-3">
            <h3 className="text-text-muted text-xs uppercase tracking-wider font-bold">{t('create.preview.title')}</h3>
            <div className="rounded-xl border border-border p-4 bg-background opacity-75">
              <div className="flex items-center gap-4">
                <div
                  className="size-12 rounded-lg flex items-center justify-center shrink-0 text-text-primary"
                  style={{ backgroundColor: color }}
                >
                  <Zap className="w-7 h-7" />
                </div>
                <div className="flex-1">
                  <div className="flex items-center gap-2">
                    <p className="text-text-primary font-semibold">{name || t('create.name')}</p>
                    {isPublic && (
                      <span className="px-1.5 py-0.5 bg-info/20 text-info text-[10px] rounded-full font-medium">
                        {t('create.preview.public')}
                      </span>
                    )}
                    {allowPublicEvents && (
                      <span className="px-1.5 py-0.5 bg-success/20 text-success text-[10px] rounded-full font-medium">
                        {t('create.preview.open')}
                      </span>
                    )}
                    {eventMode !== 'both' && (
                      <span className={`px-1.5 py-0.5 text-[10px] rounded-full font-medium ${
                        eventMode === 'click'
                          ? 'bg-warning/20 text-warning'
                          : 'bg-primary/20 text-primary'
                      }`}>
                        {eventMode === 'click' ? t('create.eventMode.click') : t('create.eventMode.batch')}
                      </span>
                    )}
                  </div>
                  {description && (
                    <p className="text-text-muted text-xs truncate">{description}</p>
                  )}
                  <p className="text-text-secondary text-sm truncate">0 {t('create.preview.events')}</p>
                </div>
              </div>
              {tags.filter((tag) => tag !== 'public').length > 0 && (
                <div className="flex flex-wrap gap-1 mt-3">
                  {tags.filter((tag) => tag !== 'public').slice(0, 3).map((tag) => (
                    <span
                      key={tag}
                      className="px-2 py-0.5 bg-surface-hover text-text-secondary text-xs rounded-full"
                    >
                      {tag}
                    </span>
                  ))}
                  {tags.filter((tag) => tag !== 'public').length > 3 && (
                    <span className="px-2 py-0.5 text-text-muted text-xs">
                      +{tags.filter((tag) => tag !== 'public').length - 3}
                    </span>
                  )}
                </div>
              )}
            </div>
          </div>
        </div>

        {/* Footer */}
        <div className="grid grid-cols-2 gap-4 p-4 border-t border-border bg-surface">
          <Button variant="ghost" onClick={handleCancel}>{t('create.cancel')}</Button>
          <Button
            variant="primary"
            onClick={handleSubmit}
            isLoading={isLoading}
            disabled={!canSubmit}
          >
            {t('create.submit')}
          </Button>
        </div>
      </div>
    </div>
  );
};
