import { PERSONAL_WORKSPACE_ID } from '@/presentation/stores/workspaceStore';

// Converts the active workspace id from the workspace store into the `owner`
// query parameter understood by GET /triggers and GET /groups.
export const ownerFilterFromWorkspace = (workspaceId: string): string =>
  workspaceId === PERSONAL_WORKSPACE_ID ? 'personal' : `tenant:${workspaceId}`;
