import { Plus, X, Zap } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { CreateGroupModal } from '@/presentation/components/features/CreateGroupModal';
import { Badge } from '@/presentation/components/ui/Badge';
import { Button } from '@/presentation/components/ui/Button';
import { ColorPicker } from '@/presentation/components/ui/ColorPicker';
import { Modal } from '@/presentation/components/ui/Modal';
import { Toggle } from '@/presentation/components/ui/Toggle';
import { useGroups } from '@/presentation/hooks/useGroups';
import { useCreateTriggerModalStore } from '@/presentation/stores/createTriggerModalStore';
import { useCreateTriggerViewModel } from '@/presentation/viewModels/useCreateTriggerViewModel';
import { AVAILABLE_COLORS } from '@/shared/constants/config';
import { slugify } from './triggerUtils';

const getApiBaseUrl = (): string => {
  const envUrl = import.meta.env.VITE_API_BASE_URL as string | undefined;
  if (envUrl?.startsWith('http')) {
    return envUrl.replace(/\/api\/v1\/?$/, '') + '/api/v1';
  }
  return `${window.location.origin}/api/v1`;
};

export const CreateTriggerModal: React.FC = () => {
  const { t } = useTranslation('triggers');
  const { isOpen, close } = useCreateTriggerModalStore();
  const { data: groups, isLoading: groupsLoading } = useGroups();
  const [isCreateGroupModalOpen, setIsCreateGroupModalOpen] = useState(false);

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
    eventMode,
    setEventMode,
    maxBatchSize,
    setMaxBatchSize,
    eventModes,
    isMaxBatchSizeValid,
    maxBatchSizeMin,
    maxBatchSizeMax,
    groupId,
    setGroupId,
  } = useCreateTriggerViewModel({
    onSuccess: close,
    onCancel: close,
  });

  useEffect(() => {
    if (isOpen) resetForm();
  }, [isOpen, resetForm]);

  const handleTagKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Enter' || event.key === ',') {
      event.preventDefault();
      handleAddTag();
    }
  };

  const selectedGroup = groups?.find((group) => group.id === groupId);
  const previewSlug = slugify(name) || t('create.preview.slugPlaceholder');
  const snippet = `curl -X POST "${getApiBaseUrl()}/triggers/<trigger-id>/events" \\
  -H "X-API-Key: $BC_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"metadata": {"host": "sekai", "status": "ok"}}'`;

  return (
    <>
      <Modal
        open={isOpen}
        onOpenChange={(open) => {
          if (!open) handleCancel();
        }}
        title={t('create.title')}
        className="!max-w-3xl"
        footer={
          <div className="flex w-full items-center justify-end gap-2">
            <Button variant="ghost" onClick={handleCancel}>
              {t('create.cancel')}
            </Button>
            <Button
              variant="primary"
              onClick={() => void handleSubmit()}
              isLoading={isLoading}
              disabled={!canSubmit}
            >
              {t('create.submit')}
            </Button>
          </div>
        }
      >
        <div className="grid max-h-[70vh] gap-6 overflow-y-auto pr-1 md:grid-cols-2">
          <div className="flex flex-col gap-4">
            <label className="flex flex-col gap-1.5">
              <span className="text-sm font-medium text-text-primary">{t('create.name')}</span>
              <input
                autoFocus
                value={name}
                onChange={(event) => setName(event.target.value)}
                placeholder={t('create.namePlaceholder')}
                className="rounded-md border border-border bg-background px-3 py-2 font-mono text-sm text-text-primary outline-none placeholder:text-text-muted focus-visible:ring-2 focus-visible:ring-primary"
              />
            </label>

            <label className="flex flex-col gap-1.5">
              <span className="text-sm font-medium text-text-primary">
                {t('create.description')}
              </span>
              <input
                value={description}
                onChange={(event) => setDescription(event.target.value)}
                placeholder={t('create.descriptionPlaceholder')}
                className="rounded-md border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none placeholder:text-text-muted focus-visible:ring-2 focus-visible:ring-primary"
              />
            </label>

            <div className="flex flex-col gap-1.5">
              <span className="text-sm font-medium text-text-primary">
                {t('create.tags')}{' '}
                <span className="font-normal text-text-muted">{t('create.optional')}</span>
              </span>
              <div className="flex flex-wrap items-center gap-1.5 rounded-md border border-border bg-background px-2 py-1.5">
                {tags
                  .filter((tag) => tag !== 'public')
                  .map((tag) => (
                    <span
                      key={tag}
                      className="inline-flex items-center gap-1 rounded-full border border-border bg-surface-elevated px-2 py-0.5 font-mono text-xs text-text-primary"
                    >
                      {tag}
                      <button
                        type="button"
                        onClick={() => handleRemoveTag(tag)}
                        aria-label={t('create.removeTag', { tag })}
                        className="text-text-secondary outline-none hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary"
                      >
                        <X className="size-3" />
                      </button>
                    </span>
                  ))}
                <input
                  value={tagInput}
                  onChange={(event) => setTagInput(event.target.value)}
                  onKeyDown={handleTagKeyDown}
                  onBlur={handleAddTag}
                  placeholder={t('create.tagsPlaceholder')}
                  className="min-w-[120px] flex-1 bg-transparent px-1 py-1 text-sm text-text-primary outline-none placeholder:text-text-muted"
                />
              </div>
            </div>

            <div className="flex flex-col gap-1.5">
              <span className="text-sm font-medium text-text-primary">{t('create.group')}</span>
              <div className="flex flex-wrap gap-1.5">
                <button
                  type="button"
                  aria-pressed={!groupId}
                  onClick={() => setGroupId(undefined)}
                  className={`rounded-full border px-2.5 py-1 text-xs font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-primary ${
                    !groupId
                      ? 'border-primary bg-primary/10 text-primary'
                      : 'border-border text-text-secondary hover:border-border-hover hover:text-text-primary'
                  }`}
                >
                  {t('create.groupNone')}
                </button>
                {groupsLoading && <span className="text-xs text-text-muted">{t('create.loadingGroups')}</span>}
                {groups?.map((group) => (
                  <button
                    key={group.id}
                    type="button"
                    aria-pressed={groupId === group.id}
                    onClick={() => setGroupId(group.id)}
                    className={`flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-primary ${
                      groupId === group.id
                        ? 'border-primary bg-primary/10 text-primary'
                        : 'border-border text-text-secondary hover:border-border-hover hover:text-text-primary'
                    }`}
                  >
                    <span
                      aria-hidden="true"
                      className="size-1.5 rounded-sm"
                      style={{ backgroundColor: group.color }}
                    />
                    {group.name}
                  </button>
                ))}
                <button
                  type="button"
                  onClick={() => setIsCreateGroupModalOpen(true)}
                  className="flex items-center gap-1 rounded-full border border-dashed border-border px-2.5 py-1 text-xs font-medium text-text-secondary outline-none transition-colors hover:border-border-hover hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary"
                >
                  <Plus className="size-3" />
                  {t('groups.create.createNew')}
                </button>
              </div>
            </div>

            <div className="flex flex-col gap-1.5">
              <span className="text-sm font-medium text-text-primary">{t('create.color')}</span>
              <ColorPicker
                colors={AVAILABLE_COLORS.map((option) => ({
                  value: option.hex,
                  label: option.name,
                  hex: option.hex,
                }))}
                value={color}
                onChange={setColor}
              />
            </div>

            <div className="flex flex-col gap-1.5">
              <span className="text-sm font-medium text-text-primary">{t('create.eventMode.title')}</span>
              <div className="flex flex-wrap gap-1.5">
                {eventModes.map((mode) => (
                  <button
                    key={mode.value}
                    type="button"
                    aria-pressed={eventMode === mode.value}
                    onClick={() => setEventMode(mode.value)}
                    className={`flex flex-1 items-center justify-center gap-1.5 rounded-md border px-2.5 py-1.5 text-xs font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-primary ${
                      eventMode === mode.value
                        ? 'border-primary bg-primary/10 text-primary'
                        : 'border-border bg-background text-text-secondary hover:border-border-hover'
                    }`}
                  >
                    {mode.icon}
                    {t(`create.eventMode.${mode.value}`)}
                  </button>
                ))}
              </div>
            </div>

            {eventMode !== 'click' && (
              <label className="flex flex-col gap-1.5">
                <span className="text-sm font-medium text-text-primary">
                  {t('create.eventMode.maxBatchSize', {
                    min: maxBatchSizeMin,
                    max: maxBatchSizeMax,
                  })}
                </span>
                <input
                  type="number"
                  min={maxBatchSizeMin}
                  max={maxBatchSizeMax}
                  value={maxBatchSize}
                  onChange={(event) => setMaxBatchSize(event.target.value)}
                  placeholder={t('create.eventMode.maxBatchSizePlaceholder')}
                  className={`w-40 rounded-md border bg-background px-3 py-2 font-mono text-sm text-text-primary outline-none focus-visible:ring-2 ${
                    isMaxBatchSizeValid
                      ? 'border-border focus-visible:ring-primary'
                      : 'border-error focus-visible:ring-error'
                  }`}
                />
                {!isMaxBatchSizeValid && (
                  <p className="text-xs text-error">
                    {t('create.eventMode.maxBatchSizeError', {
                      min: maxBatchSizeMin,
                      max: maxBatchSizeMax,
                    })}
                  </p>
                )}
              </label>
            )}

            <div className="flex items-center gap-3 border-t border-border pt-3">
              <div className="flex-1">
                <p className="text-sm font-medium text-text-primary">{t('create.visibility.makePublic')}</p>
                <p className="text-xs text-text-secondary">{t('create.visibility.makePublicDesc')}</p>
              </div>
              <Toggle checked={isPublic} onChange={setIsPublic} />
            </div>

            {isPublic && (
              <div className="flex items-center gap-3">
                <div className="flex-1">
                  <p className="text-sm font-medium text-text-primary">
                    {t('create.visibility.allowPublicEvents')}
                  </p>
                  <p className="text-xs text-text-secondary">
                    {t('create.visibility.allowPublicEventsDesc')}
                  </p>
                </div>
                <Toggle checked={allowPublicEvents} onChange={setAllowPublicEvents} />
              </div>
            )}
          </div>

          <div className="flex flex-col gap-3 rounded-lg border border-border bg-background p-4">
            <span className="text-xs uppercase tracking-widest text-text-muted">
              {t('create.preview.title')}
            </span>

            <div className="overflow-hidden rounded-lg border border-border bg-surface">
              <div className="flex items-center gap-2 border-b border-border bg-surface-elevated px-3 py-1.5">
                <span
                  aria-hidden="true"
                  className="size-2 rounded-sm"
                  style={{ backgroundColor: color }}
                />
                <span className="flex-1 truncate text-sm font-semibold text-text-primary">
                  {selectedGroup?.name ?? t('create.groupNone')}
                </span>
                <span className="text-xs text-text-secondary">
                  {t('create.preview.mode', { mode: t(`create.eventMode.${eventMode}`) })}
                </span>
              </div>
              <div className="flex items-center gap-3 px-3 py-2">
                <span className="min-w-0 flex-1 truncate font-mono text-xs text-text-primary">
                  {previewSlug}
                </span>
                <span
                  aria-hidden="true"
                  className="h-px w-12"
                  style={{ backgroundColor: color }}
                />
                <span className="font-mono text-sm font-semibold text-text-primary">0</span>
                <span className="font-mono text-xs text-text-muted">
                  {t('create.preview.never')}
                </span>
              </div>
            </div>

            <div className="flex flex-wrap gap-1.5">
              {isPublic && <Badge variant="info">{t('create.preview.public')}</Badge>}
              {allowPublicEvents && <Badge variant="success">{t('create.preview.open')}</Badge>}
              {eventMode !== 'both' && (
                <Badge variant={eventMode === 'click' ? 'warning' : 'primary'}>
                  {t(`create.eventMode.${eventMode}`)}
                </Badge>
              )}
            </div>

            <p className="text-xs text-text-muted">{t('create.preview.hint')}</p>

            <span className="text-xs uppercase tracking-widest text-text-muted">
              {t('create.preview.snippetTitle')}
            </span>
            <pre className="overflow-x-auto rounded-md border border-border bg-surface p-3 font-mono text-xs leading-relaxed text-text-secondary">
              {snippet}
            </pre>

            <div className="mt-auto flex items-center gap-2 text-xs text-text-muted">
              <Zap className="size-3.5" />
              {t('create.preview.fireHint')}
            </div>
          </div>
        </div>
      </Modal>

      <CreateGroupModal
        isOpen={isCreateGroupModalOpen}
        onClose={() => setIsCreateGroupModalOpen(false)}
        onSuccess={(group) => {
          setGroupId(group.id);
          setIsCreateGroupModalOpen(false);
        }}
      />
    </>
  );
};
