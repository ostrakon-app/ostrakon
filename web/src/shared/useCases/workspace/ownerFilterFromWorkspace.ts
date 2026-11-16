import { ALL_WORKSPACE_ID, PERSONAL_WORKSPACE_ID } from '@/shared/workspace';

// Converts the active workspace id from the workspace store into the `owner`
// query parameter understood by GET /triggers and GET /groups. The virtual All
// workspace maps to `all`. That value is a list contract only: the SSE stream
// rejects it (see streamOwnerFromWorkspace) and a create request never takes it.
export const ownerFilterFromWorkspace = (workspaceId: string): string => {
  if (workspaceId === ALL_WORKSPACE_ID) return 'all';
  return workspaceId === PERSONAL_WORKSPACE_ID ? 'personal' : `tenant:${workspaceId}`;
};

// `owner` for GET /events/stream. All is the global stream, so no owner filter.
export const streamOwnerFromWorkspace = (workspaceId: string): string | undefined =>
  workspaceId === ALL_WORKSPACE_ID ? undefined : ownerFilterFromWorkspace(workspaceId);
