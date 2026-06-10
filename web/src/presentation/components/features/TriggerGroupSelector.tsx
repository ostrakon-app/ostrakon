import { Plus } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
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

  const handleChange = (e: React.ChangeEvent<HTMLSelectElement>) => {
    const value = e.target.value;
    if (value === '__create__') {
      setIsCreateModalOpen(true);
      return;
    }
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

  return (
    <>
      <label className="flex flex-col gap-2">
        <p className="text-text-secondary text-sm font-medium leading-normal font-sans">
          {t('groups.title')}
        </p>
        <div className="relative">
          <select
            className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-12 placeholder:text-text-secondary px-4 text-base appearance-none cursor-pointer disabled:opacity-50"
            value={currentGroupId ?? ''}
            onChange={handleChange}
            disabled={isLoading || updateMutation.isPending}
          >
            <option value="">—</option>
            {groups?.map((group) => (
              <option key={group.id} value={group.id}>
                {group.name}
              </option>
            ))}
            <option value="__create__">
              + {t('groups.create.createNew')}
            </option>
          </select>
          {/* Color indicator */}
          {currentGroupId && groups && (
            <span
              className="absolute right-3 top-1/2 -translate-y-1/2 size-3 rounded-full pointer-events-none"
              style={{
                backgroundColor:
                  groups.find((g) => g.id === currentGroupId)?.color ?? 'transparent',
              }}
            />
          )}
        </div>
      </label>

      <CreateGroupModal
        isOpen={isCreateModalOpen}
        onClose={() => setIsCreateModalOpen(false)}
        onSuccess={handleGroupCreated}
      />
    </>
  );
};
