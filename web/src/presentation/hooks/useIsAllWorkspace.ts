import { ALL_WORKSPACE_ID, useWorkspaceStore } from '../stores/workspaceStore';

// True while the All workspace is active: lists mix workspaces there, so each
// row says which one it belongs to.
export const useIsAllWorkspace = (): boolean =>
  useWorkspaceStore((s) => s.activeWorkspaceId === ALL_WORKSPACE_ID);
