import { TenantRole } from '../../../domain/entities/Tenant';

export const isOwner = (role: TenantRole): boolean => role === 'owner';

export const isAdmin = (role: TenantRole): boolean => role === 'owner' || role === 'admin';

// Roles a manager can grant to other members. Owners manage everyone below
// them, admins manage members and viewers, everyone else cannot manage.
export const assignableRoles = (manager: TenantRole): TenantRole[] => {
  if (manager === 'owner') return ['admin', 'member', 'viewer'];
  if (manager === 'admin') return ['member', 'viewer'];
  return [];
};

// Deterministic initial for org/member avatars.
export const initialOf = (value: string | undefined): string =>
  (value?.replace(/[^a-zA-Z0-9]/g, '').slice(0, 2) || 'OR').toUpperCase();
