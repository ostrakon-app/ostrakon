import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Select } from '@/presentation/components/ui/Select';
import { Group } from '../../../domain/entities/Group';
import { useGroups } from '../../hooks/useGroups';
import { useUpdateTrigger } from '../../hooks/useTriggers';
import { CreateGroupModal } from './CreateGroupModal';

interface TriggerGroupSelectorProps {
  triggerId: string;
  currentGroupId?: string | null;
}

export const TriggerGroupSelector: React.FC<TriggerGroupSelectorProps> = ({
  triggerId,
  currentGroupId,
}) => {
  const { t } = useTranslation('triggers');
  const { data: groups, isLoading } = useGroups();
  const updateMutation = useUpdateTrigger();
  const [isCreateModalOpen, setIsCreateModalOpen] = useState(false);

  const handleChange = (value: string) => {
    updateMutation.mutate({
      id: triggerId,
      data: { group_id: value || null },
    });
  };

  const handleGroupCreated = (group: Group) => {
    updateMutation.mutate({
      id: triggerId,
      data: { group_id: group.id },
    });
  };

  const selectedGroupColor =
    currentGroupId && groups ? (groups.find((g) => g.id === currentGroupId)?.color ?? 'transparent') : undefined;

  return (
    <>
      <label className="flex flex-col gap-2">
        <p className="text-text-secondary text-sm font-medium leading-normal font-sans">
          {t('groups.title')}
        </p>
        <Select
          value={currentGroupId ?? ''}
          onChange={handleChange}
          options={[
            { value: '', label: '—' },
            ...(groups ?? []).map((group) => ({ value: group.id, label: group.name })),
          ]}
          aria-label={t('groups.title')}
          disabled={isLoading || updateMutation.isPending}
          className="w-full"
          leading={
            selectedGroupColor ? (
              <span
                aria-hidden="true"
                className="size-3 shrink-0 rounded-full"
                style={{ backgroundColor: selectedGroupColor }}
              />
            ) : undefined
          }
          footer={(close) => (
            <button
              type="button"
              onClick={() => {
                close();
                setIsCreateModalOpen(true);
              }}
              className="text-text-secondary hover:bg-surface-hover hover:text-text-primary flex w-full items-center gap-2 px-3 py-2 text-sm"
            >
              + {t('groups.create.createNew')}
            </button>
          )}
        />
      </label>

      <CreateGroupModal
        isOpen={isCreateModalOpen}
        onClose={() => setIsCreateModalOpen(false)}
        onSuccess={handleGroupCreated}
      />
    </>
  );
};
