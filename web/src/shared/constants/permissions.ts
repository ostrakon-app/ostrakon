// Permission types for trigger and group operations
export type PermissionKey = 'read' | 'stats' | 'hit' | 'write' | 'delete' | 'share' | 'transfer' | 'manage';

// API key scope resources
export type ApiKeyResource = 'trigger' | 'group';

export interface PermissionOption {
  key: PermissionKey;
  labelKey: string;
  descriptionKey: string;
  isDangerous?: boolean;
}

export const TRIGGER_PERMISSIONS: PermissionOption[] = [
  // View permissions
  { key: 'read', labelKey: 'permissions.read.label', descriptionKey: 'permissions.read.description' },
  { key: 'stats', labelKey: 'permissions.stats.label', descriptionKey: 'permissions.stats.description' },

  // Event permissions
  { key: 'hit', labelKey: 'permissions.hit.label', descriptionKey: 'permissions.hit.description' },

  // Configuration permissions
  { key: 'write', labelKey: 'permissions.write.label', descriptionKey: 'permissions.write.description' },

  // Admin permissions
  { key: 'delete', labelKey: 'permissions.delete.label', descriptionKey: 'permissions.delete.description', isDangerous: true },
  { key: 'share', labelKey: 'permissions.share.label', descriptionKey: 'permissions.share.description' },
  { key: 'transfer', labelKey: 'permissions.transfer.label', descriptionKey: 'permissions.transfer.description', isDangerous: true },

  // Full access
  { key: 'manage', labelKey: 'permissions.manage.label', descriptionKey: 'permissions.manage.description', isDangerous: true },
];

// API keys: all permissions
export const API_KEY_PERMISSIONS = TRIGGER_PERMISSIONS;

// Group permissions for API keys (no hit/share/transfer on groups)
export const GROUP_PERMISSIONS: PermissionOption[] = [
  // View permissions
  { key: 'read', labelKey: 'groupPermissions.read.label', descriptionKey: 'groupPermissions.read.description' },
  { key: 'stats', labelKey: 'groupPermissions.stats.label', descriptionKey: 'groupPermissions.stats.description' },

  // Configuration permissions
  { key: 'write', labelKey: 'groupPermissions.write.label', descriptionKey: 'groupPermissions.write.description' },

  // Admin permissions
  { key: 'delete', labelKey: 'groupPermissions.delete.label', descriptionKey: 'groupPermissions.delete.description', isDangerous: true },

  // Full access
  { key: 'manage', labelKey: 'groupPermissions.manage.label', descriptionKey: 'groupPermissions.manage.description', isDangerous: true },
];

// Sharing invitations: exclude transfer (owner-only action)
export const SHARING_PERMISSIONS = TRIGGER_PERMISSIONS.filter(p => p.key !== 'transfer');

// Default selections
export const DEFAULT_API_KEY_PERMISSIONS: PermissionKey[] = ['read', 'hit'];
export const DEFAULT_GROUP_PERMISSIONS: PermissionKey[] = ['read'];
export const DEFAULT_SHARING_PERMISSIONS: PermissionKey[] = ['read'];
