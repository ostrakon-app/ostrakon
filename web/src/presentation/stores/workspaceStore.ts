import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import { PERSONAL_WORKSPACE_ID } from '../../shared/workspace';

export { PERSONAL_WORKSPACE_ID };

interface WorkspaceState {
  activeWorkspaceId: string;
  setActiveWorkspace: (id: string) => void;
}

// Persisted so the selection survives navigation and reloads. This is the only
// source of truth: the shell switcher and the organization pages both read and
// write it, so a switch in one view shows up in the other without a reload.
export const useWorkspaceStore = create<WorkspaceState>()(
  persist(
    (set) => ({
      activeWorkspaceId: PERSONAL_WORKSPACE_ID,

      setActiveWorkspace: (activeWorkspaceId) => {
        set({ activeWorkspaceId });
      },
    }),
    {
      name: 'bc-workspace',
    },
  ),
);
