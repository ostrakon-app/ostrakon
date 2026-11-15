import { create } from 'zustand';
import { persist } from 'zustand/middleware';

// The personal workspace is the default until an organization is selected.
export const PERSONAL_WORKSPACE_ID = 'personal';

interface WorkspaceState {
  activeWorkspaceId: string;
  setActiveWorkspace: (id: string) => void;
}

// Persisted so the selection survives navigation and reloads. The shell
// switcher still keeps its own local state (P7 — organizations); this store is
// the shared source the organization pages read and write.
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
