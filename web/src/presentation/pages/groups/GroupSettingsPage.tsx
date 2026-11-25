import { useQueryClient } from '@tanstack/react-query';
import { ListChecks, Plus, Settings2, Trash2, TriangleAlert } from 'lucide-react';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router-dom';
import { toast } from 'sonner';
import { groupIconNode, groupIconOptions } from '@/presentation/components/features/groupIcons';
import { SettingsSection } from '@/presentation/components/features/settings';
import { Button } from '@/presentation/components/ui/Button';
import { ColorPicker } from '@/presentation/components/ui/ColorPicker';
import { ConfirmDialog } from '@/presentation/components/ui/ConfirmDialog';
import { IconPicker } from '@/presentation/components/ui/IconPicker';
import { NotFound } from '@/presentation/components/ui/NotFound';
import { Skeleton } from '@/presentation/components/ui/Skeleton';
import { Tabs, type TabItem } from '@/presentation/components/ui/Tabs';
import { useColorOptions } from '@/presentation/hooks/useColorOptions';
import {
  GROUPS_QUERY_KEY,
  useDeleteGroup,
  useGroup,
  useUpdateGroup,
} from '@/presentation/hooks/useGroups';
import { useTriggers, useUpdateTrigger } from '@/presentation/hooks/useTriggers';
import { AVAILABLE_COLORS } from '@/shared/constants/config';
import { resolveChartColor } from '@/shared/utils/chartColor';

const DEFAULT_ICON = 'folder';

const SECTIONS = [
  { id: 'general', labelKey: 'groups.settings.general.title', icon: Settings2 },
  { id: 'members', labelKey: 'groups.settings.members.title', icon: ListChecks },
  { id: 'danger', labelKey: 'groups.settings.danger.title', icon: TriangleAlert },
] as const;

export const GroupSettingsPage: React.FC = () => {
  const { t } = useTranslation('triggers');
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const { data: group, isLoading: isLoadingGroup } = useGroup(id ?? '');
  const { data: allTriggers, isLoading: isLoadingTriggers } = useTriggers();
  const updateGroup = useUpdateGroup();
  const deleteGroup = useDeleteGroup();
  const updateTrigger = useUpdateTrigger();

  const [name, setName] = useState('');
  const [color, setColor] = useState<string>(AVAILABLE_COLORS[0].hex);
  const [icon, setIcon] = useState(DEFAULT_ICON);
  const [confirmDelete, setConfirmDelete] = useState(false);
  // Seed the form once per group so background refetches do not clobber unsaved edits.
  const initializedGroupId = useRef<string | null>(null);

  useEffect(() => {
    if (group && initializedGroupId.current !== group.id) {
      initializedGroupId.current = group.id;
      setName(group.name);
      setColor(group.color);
      setIcon(group.icon || DEFAULT_ICON);
    }
  }, [group]);

  const iconOptions = useMemo(() => groupIconOptions((key) => t(key)), [t]);
  const colorOptions = useColorOptions();

  const groupTriggers = useMemo(
    () => (allTriggers ?? []).filter((trigger) => trigger.groupId === id),
    [allTriggers, id],
  );
  const addableTriggers = useMemo(
    () => (allTriggers ?? []).filter((trigger) => !trigger.groupId),
    [allTriggers],
  );

  if (!group && isLoadingGroup) {
    return (
      <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
        <Skeleton className="h-10 w-64" />
        <Skeleton className="h-10 w-full" />
        <Skeleton className="h-64 w-full" />
      </div>
    );
  }

  if (!group) {
    return (
      <div className="flex h-full items-center justify-center p-10">
        <NotFound title={t('groups.settings.title')} description={t('groups.details.noTriggers')} />
      </div>
    );
  }

  const isDirty =
    name !== group.name || color !== group.color || icon !== (group.icon || DEFAULT_ICON);
  const canSubmit = isDirty && name.trim().length > 0 && !updateGroup.isPending;

  const handleSubmit = async () => {
    if (!id || !canSubmit) return;
    try {
      const updated = await updateGroup.mutateAsync({
        id,
        data: { name: name.trim(), color, icon },
      });
      // Re-seed from the server response in case the API normalizes values.
      initializedGroupId.current = updated.id;
      setName(updated.name);
      setColor(updated.color);
      setIcon(updated.icon || DEFAULT_ICON);
      toast.success(t('groups.settings.saved'));
    } catch {
      toast.error(t('groups.settings.saveError'));
    }
  };

  const handleDiscard = () => {
    setName(group.name);
    setColor(group.color);
    setIcon(group.icon || DEFAULT_ICON);
  };

  const handleMemberChange = async (triggerId: string, groupId: string | null) => {
    try {
      await updateTrigger.mutateAsync({ id: triggerId, data: { group_id: groupId } });
      queryClient.invalidateQueries({ queryKey: GROUPS_QUERY_KEY });
      queryClient.invalidateQueries({ queryKey: ['group', id] });
    } catch {
      toast.error(t('groups.settings.members.error'));
    }
  };

  const handleDelete = async () => {
    if (!id) return;
    try {
      await deleteGroup.mutateAsync(id);
      navigate('/dashboard');
    } catch {
      toast.error(t('groups.settings.danger.deleteError'));
    } finally {
      setConfirmDelete(false);
    }
  };

  const scrollTo = (sectionId: string) => {
    document
      .getElementById(`group-settings-${sectionId}`)
      ?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  };

  const tabs: TabItem[] = [
    { id: 'overview', label: t('groups.details.overview') },
    { id: 'settings', label: t('groups.details.settings') },
  ];

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <span
          aria-hidden="true"
          className={`flex size-9 shrink-0 items-center justify-center rounded-md ${resolveChartColor(color).tileTextClass}`}
          style={{ backgroundColor: resolveChartColor(color).cssVar }}
        >
          {groupIconNode(icon)}
        </span>
        <div className="min-w-[200px] flex-1">
          <h1 className="font-display text-text-primary text-2xl font-bold tracking-tight">
            {name || group.name}
          </h1>
          <p className="text-text-secondary text-sm">
            {t('groups.card.triggers', { count: group.triggerCount })}
          </p>
        </div>
        <p className="text-primary-text text-4xl leading-none font-bold tracking-tight tabular-nums">
          {group.totalEvents.toLocaleString()}
        </p>
      </div>

      <Tabs
        items={tabs}
        value="settings"
        onValueChange={(value) => {
          if (value === 'overview') navigate(`/group/${id}`);
        }}
      />

      {/* The design has no save bar, but name, color and icon are only persisted
          by an explicit PATCH /groups/:id — the member list applies immediately. */}
      <div className="border-border bg-background/90 sticky top-0 z-10 -mx-1 flex flex-wrap items-center justify-between gap-2 border-b px-1 py-2.5 backdrop-blur-sm">
        <p className="text-text-secondary text-xs">{t('groups.settings.saveHint')}</p>
        <div className="flex items-center gap-2">
          <Button
            variant="ghost"
            className="!px-3 !py-1.5 !text-sm"
            onClick={handleDiscard}
            disabled={!isDirty}
          >
            {t('groups.settings.discard')}
          </Button>
          <Button
            variant="primary"
            className="!px-3 !py-1.5 !text-sm"
            onClick={() => void handleSubmit()}
            isLoading={updateGroup.isPending}
            disabled={!canSubmit}
          >
            {t('groups.settings.save')}
          </Button>
        </div>
      </div>

      <div className="flex flex-wrap items-start gap-6">
        <nav
          aria-label={t('groups.settings.title')}
          className="sticky top-16 flex w-[180px] shrink-0 flex-col gap-0.5"
        >
          {SECTIONS.map((section) => (
            <button
              key={section.id}
              type="button"
              onClick={() => scrollTo(section.id)}
              className={`hover:bg-surface-hover focus-visible:ring-primary flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-left text-sm font-medium transition-colors outline-none focus-visible:ring-2 ${
                section.id === 'danger'
                  ? 'text-error'
                  : 'text-text-secondary hover:text-text-primary'
              }`}
            >
              <section.icon className="size-4 shrink-0" aria-hidden="true" />
              <span>{t(section.labelKey)}</span>
            </button>
          ))}
        </nav>

        <div className="flex min-w-[300px] flex-1 flex-col gap-5">
          <div id="group-settings-general" className="scroll-mt-20">
            <SettingsSection title={t('groups.settings.general.title')}>
              <div className="flex flex-col gap-4">
                <label className="flex flex-col gap-1.5">
                  <span className="text-text-primary text-sm font-medium">
                    {t('groups.settings.general.name')}
                  </span>
                  <input
                    value={name}
                    onChange={(event) => setName(event.target.value)}
                    placeholder={t('groups.create.namePlaceholder')}
                    className="border-border bg-background text-text-primary placeholder:text-text-secondary focus-visible:ring-primary rounded-md border px-3 py-2 text-sm outline-none focus-visible:ring-2"
                  />
                </label>

                <div className="flex flex-col gap-1.5">
                  <span className="text-text-primary text-sm font-medium">
                    {t('groups.settings.general.icon')}
                  </span>
                  <IconPicker icons={iconOptions} value={icon} onChange={setIcon} />
                </div>

                <div className="flex flex-col gap-1.5">
                  <span className="text-text-primary text-sm font-medium">
                    {t('groups.settings.general.color')}
                  </span>
                  <ColorPicker colors={colorOptions} value={color} onChange={setColor} />
                </div>
              </div>
            </SettingsSection>
          </div>

          <div id="group-settings-members" className="scroll-mt-20">
            <SettingsSection title={t('groups.settings.members.title')}>
              <div className="flex flex-col">
                {isLoadingTriggers ? (
                  <p className="text-text-secondary py-2 text-sm">
                    {t('groups.settings.members.loading')}
                  </p>
                ) : groupTriggers.length === 0 ? (
                  <p className="text-text-secondary py-2 text-sm">
                    {t('groups.settings.members.empty')}
                  </p>
                ) : (
                  groupTriggers.map((trigger) => (
                    <div
                      key={trigger.id}
                      className="border-border flex items-center gap-2 border-t py-2 first:border-t-0"
                    >
                      <span className="text-text-primary min-w-0 flex-1 truncate font-mono text-xs">
                        {trigger.name}
                      </span>
                      <button
                        type="button"
                        onClick={() => void handleMemberChange(trigger.id, null)}
                        disabled={updateTrigger.isPending}
                        className="text-text-secondary hover:text-error focus-visible:ring-primary rounded px-1 text-xs transition-colors outline-none focus-visible:ring-2"
                      >
                        {t('groups.settings.members.remove')}
                      </button>
                    </div>
                  ))
                )}

                <div className="border-border flex flex-wrap items-center gap-2 border-t pt-3">
                  <span className="text-text-secondary mr-1 text-xs">
                    {t('groups.settings.members.addTitle')}
                  </span>
                  {addableTriggers.map((trigger) => (
                    <button
                      key={trigger.id}
                      type="button"
                      onClick={() => void handleMemberChange(trigger.id, id ?? null)}
                      disabled={updateTrigger.isPending}
                      className="border-border-strong text-text-primary hover:border-primary focus-visible:ring-primary inline-flex items-center gap-1 rounded-full border border-dashed px-2.5 py-0.5 font-mono text-xs transition-colors outline-none focus-visible:ring-2"
                    >
                      <Plus className="size-3" />
                      {trigger.name}
                    </button>
                  ))}
                  {!isLoadingTriggers && addableTriggers.length === 0 && (
                    <span className="text-text-secondary text-xs">
                      {t('groups.settings.members.noneAddable')}
                    </span>
                  )}
                </div>
              </div>
            </SettingsSection>
          </div>

          <div id="group-settings-danger" className="scroll-mt-20">
            <section>
              <h2 className="text-text-secondary mb-3 px-1 text-xs font-medium tracking-widest uppercase">
                {t('groups.settings.danger.title')}
              </h2>
              <div className="border-error bg-surface flex flex-col rounded-lg border p-4">
                <div className="flex flex-wrap items-center gap-3">
                  <p className="text-error min-w-[200px] flex-1 text-sm">
                    {t('groups.settings.danger.deleteDescription')}
                  </p>
                  <Button
                    variant="outline"
                    icon={<Trash2 className="size-4" />}
                    onClick={() => setConfirmDelete(true)}
                    className="border-error text-error hover:bg-error/10"
                  >
                    {t('groups.settings.danger.delete')}
                  </Button>
                </div>
              </div>
            </section>
          </div>
        </div>
      </div>

      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={setConfirmDelete}
        title={t('groups.settings.danger.deleteConfirmTitle')}
        consequence={t('groups.settings.danger.deleteConfirmMessage')}
        confirmLabel={t('groups.settings.danger.deleteConfirmButton')}
        cancelLabel={t('groups.settings.danger.deleteCancelButton')}
        onConfirm={() => void handleDelete()}
        isLoading={deleteGroup.isPending}
      />
    </div>
  );
};
