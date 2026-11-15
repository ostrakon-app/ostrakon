import { toast } from 'sonner';
import type { HttpError } from '../../infrastructure/api/httpClient';
import { PERSONAL_WORKSPACE_ID, useWorkspaceStore } from '../stores/workspaceStore';

export const isForbiddenError = (err: unknown): err is HttpError =>
  err instanceof Error && (err as HttpError).status === 403;

// A 403 on an owner-scoped list means the account lost access to the workspace
// (left or removed from the tenant). Reset to the personal workspace and show a
// toast instead of surfacing an error screen. Guarded so the concurrent trigger
// and group queries only reset/toast once.
export const fallbackToPersonalWorkspace = (workspaceId: string, message: string): void => {
  if (useWorkspaceStore.getState().activeWorkspaceId !== workspaceId) return;
  useWorkspaceStore.getState().setActiveWorkspace(PERSONAL_WORKSPACE_ID);
  toast.error(message);
};
