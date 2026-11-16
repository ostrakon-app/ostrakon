import React, { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { Group } from '@/domain/entities/Group';
import { Button } from '@/presentation/components/ui/Button';
import { ColorPicker } from '@/presentation/components/ui/ColorPicker';
import { IconPicker } from '@/presentation/components/ui/IconPicker';
import { Modal } from '@/presentation/components/ui/Modal';
import { useCreateGroup } from '@/presentation/hooks/useGroups';
import { useTenants } from '@/presentation/hooks/useTenants';
import { PERSONAL_WORKSPACE_ID, useWorkspaceStore } from '@/presentation/stores/workspaceStore';
import { AVAILABLE_COLORS } from '@/shared/constants/config';
import { ownerFilterFromWorkspace } from '@/shared/useCases/workspace';
import { groupIconNode, groupIconOptions } from './groupIcons';

interface CreateGroupModalProps {
  isOpen: boolean;
  onClose: () => void;
  onSuccess?: (group: Group) => void;
}

const DEFAULT_COLOR = AVAILABLE_COLORS[0].hex;
const DEFAULT_ICON = 'folder';

export const CreateGroupModal: React.FC<CreateGroupModalProps> = ({
  isOpen,
  onClose,
  onSuccess,
}) => {
  const { t } = useTranslation('triggers');
  const createMutation = useCreateGroup();
  const activeWorkspaceId = useWorkspaceStore((s) => s.activeWorkspaceId);
  const { data: tenants = [] } = useTenants();

  const workspaceLabel =
    activeWorkspaceId === PERSONAL_WORKSPACE_ID
      ? t('groups.create.ownerPersonal')
      : tenants.find((tenant) => tenant.id === activeWorkspaceId)?.name ?? activeWorkspaceId;

  const [name, setName] = useState('');
  const [color, setColor] = useState<string>(DEFAULT_COLOR);
  const [icon, setIcon] = useState(DEFAULT_ICON);

  const iconOptions = useMemo(() => groupIconOptions((key) => t(key)), [t]);
  const colorOptions = useMemo(
    () =>
      AVAILABLE_COLORS.map((option) => ({
        value: option.hex,
        label: t(`groups.colors.${option.name.toLowerCase()}`),
        hex: option.hex,
      })),
    [t],
  );

  // Reset form when modal opens
  useEffect(() => {
    if (isOpen) {
      setName('');
      setColor(DEFAULT_COLOR);
      setIcon(DEFAULT_ICON);
    }
  }, [isOpen]);

  const canSubmit = name.trim().length > 0 && !createMutation.isPending;

  const handleSubmit = async () => {
    if (!canSubmit) return;
    try {
      const group = await createMutation.mutateAsync({
        name: name.trim(),
        color,
        icon,
        owner: ownerFilterFromWorkspace(activeWorkspaceId),
      });
      toast.success(t('groups.create.success'));
      onSuccess?.(group);
      onClose();
    } catch {
      toast.error(t('groups.create.error'));
    }
  };

  return (
    <Modal
      open={isOpen}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={t('groups.create.title')}
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            {t('groups.create.cancel')}
          </Button>
          <Button
            variant="primary"
            onClick={() => void handleSubmit()}
            isLoading={createMutation.isPending}
            disabled={!canSubmit}
          >
            {t('groups.create.submit')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-xs text-text-muted">
          {t('groups.create.ownerLabel')} · <span className="text-text-primary">{workspaceLabel}</span>
        </p>

        <label className="flex flex-col gap-1.5">
          <span className="text-text-primary text-sm font-medium">{t('groups.create.name')}</span>
          <input
            value={name}
            onChange={(event) => setName(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'Enter') void handleSubmit();
            }}
            placeholder={t('groups.create.namePlaceholder')}
            className="border-border bg-background text-text-primary placeholder:text-text-muted focus-visible:ring-primary rounded-md border px-3 py-2 text-sm outline-none focus-visible:ring-2"
          />
        </label>

        <div className="flex flex-col gap-1.5">
          <span className="text-text-primary text-sm font-medium">{t('groups.create.icon')}</span>
          <IconPicker icons={iconOptions} value={icon} onChange={setIcon} />
        </div>

        <div className="flex flex-col gap-1.5">
          <span className="text-text-primary text-sm font-medium">{t('groups.create.color')}</span>
          <ColorPicker colors={colorOptions} value={color} onChange={setColor} />
        </div>

        <div className="border-border bg-background flex items-center gap-2.5 rounded-md border p-3">
          <span
            aria-hidden="true"
            className="flex size-8 shrink-0 items-center justify-center rounded-md text-white"
            style={{ backgroundColor: color }}
          >
            {groupIconNode(icon)}
          </span>
          <div className="min-w-0">
            <p className="text-text-primary truncate font-semibold">
              {name.trim() || t('groups.create.previewName')}
            </p>
            <p className="text-text-muted text-xs">{t('groups.create.previewHint')}</p>
          </div>
        </div>
      </div>
    </Modal>
  );
};
