import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import { migrateLegacyStorageKey } from '@/shared/utils/migrateStorageKey';
import { ALL_WORKSPACE_ID, PERSONAL_WORKSPACE_ID } from '../../shared/workspace';

export { ALL_WORKSPACE_ID, PERSONAL_WORKSPACE_ID };

const WORKSPACE_KEY = 'os-workspace';
migrateLegacyStorageKey('bc-workspace', WORKSPACE_KEY);

interface WorkspaceState {
  activeWorkspaceId: string;
  // True once the user picked a workspace. Until then the default (All with an
  // organization, Personal without) applies, and the shell settles it when the
  // tenant list is known.
  chosen: boolean;
  setActiveWorkspace: (id: string) => void;
  // Falls back to a default: keeps `chosen` false so the shell re-resolves it.
  applyDefaultWorkspace: (id: string) => void;
}

// Persisted so the selection survives navigation and reloads. This is the only
// source of truth: the shell switcher and the organization pages both read and
// write it, so a switch in one view shows up in the other without a reload.
export const useWorkspaceStore = create<WorkspaceState>()(
  persist(
    (set) => ({
      activeWorkspaceId: ALL_WORKSPACE_ID,
      chosen: false,

      setActiveWorkspace: (activeWorkspaceId) => {
        set({ activeWorkspaceId, chosen: true });
      },

      applyDefaultWorkspace: (activeWorkspaceId) => {
        set({ activeWorkspaceId, chosen: false });
      },
    }),
    {
      name: WORKSPACE_KEY,
      version: 1,
      // Before v1 the store only held an explicit selection.
      migrate: (persisted) => ({ ...(persisted as object), chosen: true }) as WorkspaceState,
    },
  ),
);
