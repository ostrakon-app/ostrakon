// The personal workspace is the default until an organization is selected.
export const PERSONAL_WORKSPACE_ID = 'personal';

// Virtual workspace: everything the account sees (personal, organizations,
// triggers shared by grant). It is not a tenant id (those are UUIDs).
export const ALL_WORKSPACE_ID = 'all';

// Roles allowed to create triggers and groups in an organization. A viewer is
// read-only (API requireTenantManager).
const CREATOR_ROLES: readonly string[] = ['owner', 'admin', 'member'];

export const canCreateInTenantRole = (role: string | undefined): boolean =>
  role !== undefined && CREATOR_ROLES.includes(role);

// An account attached to at least one organization lands on All, the others on
// Personal (All stays selectable).
export const defaultWorkspaceId = (tenantCount: number): string =>
  tenantCount > 0 ? ALL_WORKSPACE_ID : PERSONAL_WORKSPACE_ID;

// Workspace to use once the tenant list is known. A choice the user made wins
// while it is still valid; without one, or when it points at a left
// organization, the default applies.
export const resolveWorkspaceId = (
  activeWorkspaceId: string,
  chosen: boolean,
  tenantIds: readonly string[],
): string => {
  const fallback = defaultWorkspaceId(tenantIds.length);
  if (!chosen) return fallback;
  if (activeWorkspaceId === PERSONAL_WORKSPACE_ID || activeWorkspaceId === ALL_WORKSPACE_ID) {
    return activeWorkspaceId;
  }
  return tenantIds.includes(activeWorkspaceId) ? activeWorkspaceId : fallback;
};
