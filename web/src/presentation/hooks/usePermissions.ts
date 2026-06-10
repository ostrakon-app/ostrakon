import { PermissionKey } from '../../shared/constants/permissions';
import { useAuthStore } from '../stores/authStore';
import { useTriggerAccess } from './useTriggerAccess';
import { useTrigger } from './useTriggers';

const ALL_PERMISSIONS: PermissionKey[] = [
  'read',
  'stats',
  'hit',
  'write',
  'delete',
  'share',
  'transfer',
  'manage',
];

export function useHasManagePermission(triggerId: string) {
  const currentUserId = useAuthStore((state) => state.account?.id);
  const { data: trigger, isLoading: isTriggerLoading } = useTrigger(triggerId, '24h');
  const { data: accessList, isLoading: isAccessLoading } = useTriggerAccess(triggerId);

  const isOwner = trigger?.accountId === currentUserId;
  const hasManageAccess =
    accessList?.some(
      (access) => access.accountId === currentUserId && access.permissions.includes('manage')
    ) ?? false;

  return {
    hasManagePermission: isOwner || hasManageAccess,
    isLoading: isTriggerLoading || isAccessLoading,
    isOwner,
  };
}

export function useUserPermissions(triggerId: string) {
  const currentUserId = useAuthStore((state) => state.account?.id);
  const { data: trigger, isLoading: isTriggerLoading } = useTrigger(triggerId, '24h');
  const { data: accessList, isLoading: isAccessLoading } = useTriggerAccess(triggerId);

  const isOwner = trigger?.accountId === currentUserId;

  const permissions: PermissionKey[] = isOwner
    ? ALL_PERMISSIONS
    : ((accessList?.find((a) => a.accountId === currentUserId)?.permissions as PermissionKey[]) ??
        []);

  const hasPermission = (permission: PermissionKey) =>
    isOwner || permissions.includes(permission) || permissions.includes('manage');

  return {
    permissions,
    isOwner,
    isLoading: isTriggerLoading || isAccessLoading,
    hasPermission,
  };
}
