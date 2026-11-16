import { toast } from 'sonner';
import type { HttpError } from '../../infrastructure/api/httpClient';
import { PERSONAL_WORKSPACE_ID } from '../../shared/workspace';
import { useWorkspaceStore } from '../stores/workspaceStore';

export const isForbiddenError = (err: unknown): err is HttpError =>
  err instanceof Error && (err as HttpError).status === 403;

// A 403 on an owner-scoped list means the account lost access to the workspace
// (left or removed from the tenant). Reset to the personal workspace and show a
// toast instead of surfacing an error screen. Returns true only when a fallback
// actually happened: a 403 on the personal workspace is a genuine error, and a
// sibling query may already have reset the workspace.
export const fallbackToPersonalWorkspace = (workspaceId: string, message: string): boolean => {
  if (workspaceId === PERSONAL_WORKSPACE_ID) return false;

  const { activeWorkspaceId, setActiveWorkspace } = useWorkspaceStore.getState();
  if (activeWorkspaceId !== workspaceId) return false;

  setActiveWorkspace(PERSONAL_WORKSPACE_ID);
  toast.error(message);
  return true;
};
