import { useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ownerFilterFromWorkspace } from '../../shared/useCases/workspace';
import { ALL_WORKSPACE_ID, PERSONAL_WORKSPACE_ID } from '../../shared/workspace';
import { useWorkspaceStore } from '../stores/workspaceStore';
import { useCreatableTenants } from './useTenants';

export interface CreateWorkspaceOption {
  value: string;
  label: string;
}

// The "Workspace" field of the trigger and group create forms. It offers the
// personal workspace and the organizations the caller can create in (not a
// viewer), starts on the active workspace (Personal when that is All) and
// yields the concrete `owner` for the create request, never `all`.
export function useCreateWorkspace() {
  const { t } = useTranslation('common');
  const activeWorkspaceId = useWorkspaceStore((s) => s.activeWorkspaceId);
  const creatableTenants = useCreatableTenants();
  const [selected, setSelected] = useState<string | undefined>();

  const options: CreateWorkspaceOption[] = [
    { value: PERSONAL_WORKSPACE_ID, label: t('workspace.personal') },
    ...creatableTenants.map((tenant) => ({ value: tenant.id, label: tenant.name })),
  ];

  const isOffered = (id: string | undefined): id is string =>
    id !== undefined && options.some((option) => option.value === id);

  // Follows the active workspace until the user picks one; a workspace the
  // caller cannot create in (viewer, left) falls back to Personal.
  const initial = isOffered(activeWorkspaceId) ? activeWorkspaceId : PERSONAL_WORKSPACE_ID;
  const workspaceId = isOffered(selected) ? selected : initial;

  const reset = useCallback(() => setSelected(undefined), []);

  return {
    workspaceId,
    setWorkspaceId: setSelected,
    options,
    owner: ownerFilterFromWorkspace(workspaceId),
    reset,
    isAllActive: activeWorkspaceId === ALL_WORKSPACE_ID,
  };
}
