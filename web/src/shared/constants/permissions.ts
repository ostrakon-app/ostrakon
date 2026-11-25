// Permission types for trigger and group operations
export type PermissionKey = 'read' | 'stats' | 'hit' | 'write' | 'delete' | 'share' | 'transfer' | 'manage';

// API key scope resources (resource-first scope builder)
export type ApiKeyResource = 'trigger' | 'group' | 'key' | 'tenant';

// Resources as they appear inside generated scopes. tenant:member is the
// four-segment resource: tenant:member:<action>:<tenantID>.
export type ApiKeyScopeResource = ApiKeyResource | 'tenant:member';

// Actions available on one API key scope resource. `admin` only exists for
// tenants, and `remove` maps to `delete` for tenant members.
export type ApiKeyAction =
  | 'create'
  | 'read'
  | 'stats'
  | 'hit'
  | 'write'
  | 'share'
  | 'delete'
  | 'transfer'
  | 'manage'
  | 'admin';

export interface PermissionOption {
  key: PermissionKey;
  labelKey: string;
  descriptionKey: string;
  isDangerous?: boolean;
}

export interface ApiKeyScopeOption {
  action: ApiKeyAction;
  labelKey: string;
  descriptionKey: string;
  isDangerous?: boolean;
}

export interface ApiKeyScopeSection {
  resource: ApiKeyScopeResource;
  titleKey?: string;
  options: ApiKeyScopeOption[];
}

export interface ApiKeyScopeDraft {
  resource: ApiKeyResource;
  actions: Partial<Record<ApiKeyScopeResource, ApiKeyAction[]>>;
  triggerTarget: 'all' | 'specific';
  triggerId?: string;
  tenantTarget: 'all' | 'specific';
  tenantId?: string;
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

// --- API key scope builder (resource-first) ---

const triggerScopeOptions: ApiKeyScopeOption[] = [
  { action: 'create', labelKey: 'apiKeys.permissions.trigger.create.label', descriptionKey: 'apiKeys.permissions.trigger.create.description' },
  { action: 'read', labelKey: 'permissions.read.label', descriptionKey: 'permissions.read.description' },
  { action: 'stats', labelKey: 'permissions.stats.label', descriptionKey: 'permissions.stats.description' },
  { action: 'hit', labelKey: 'permissions.hit.label', descriptionKey: 'permissions.hit.description' },
  { action: 'write', labelKey: 'permissions.write.label', descriptionKey: 'permissions.write.description' },
  { action: 'share', labelKey: 'permissions.share.label', descriptionKey: 'permissions.share.description' },
  { action: 'delete', labelKey: 'permissions.delete.label', descriptionKey: 'permissions.delete.description', isDangerous: true },
  { action: 'transfer', labelKey: 'permissions.transfer.label', descriptionKey: 'permissions.transfer.description', isDangerous: true },
  { action: 'manage', labelKey: 'permissions.manage.label', descriptionKey: 'permissions.manage.description', isDangerous: true },
];

const groupScopeOptions: ApiKeyScopeOption[] = [
  { action: 'read', labelKey: 'groupPermissions.read.label', descriptionKey: 'groupPermissions.read.description' },
  { action: 'stats', labelKey: 'groupPermissions.stats.label', descriptionKey: 'groupPermissions.stats.description' },
  { action: 'write', labelKey: 'groupPermissions.write.label', descriptionKey: 'groupPermissions.write.description' },
  { action: 'delete', labelKey: 'groupPermissions.delete.label', descriptionKey: 'groupPermissions.delete.description', isDangerous: true },
  { action: 'manage', labelKey: 'groupPermissions.manage.label', descriptionKey: 'groupPermissions.manage.description', isDangerous: true },
];

const keyScopeOptions: ApiKeyScopeOption[] = [
  { action: 'manage', labelKey: 'apiKeys.permissions.key.manage.label', descriptionKey: 'apiKeys.permissions.key.manage.description', isDangerous: true },
];

const tenantScopeOptions: ApiKeyScopeOption[] = [
  { action: 'read', labelKey: 'apiKeys.permissions.tenant.read.label', descriptionKey: 'apiKeys.permissions.tenant.read.description' },
  { action: 'write', labelKey: 'apiKeys.permissions.tenant.write.label', descriptionKey: 'apiKeys.permissions.tenant.write.description' },
  { action: 'delete', labelKey: 'apiKeys.permissions.tenant.delete.label', descriptionKey: 'apiKeys.permissions.tenant.delete.description', isDangerous: true },
  { action: 'admin', labelKey: 'apiKeys.permissions.tenant.admin.label', descriptionKey: 'apiKeys.permissions.tenant.admin.description', isDangerous: true },
];

const tenantMemberScopeOptions: ApiKeyScopeOption[] = [
  { action: 'read', labelKey: 'apiKeys.permissions.member.read.label', descriptionKey: 'apiKeys.permissions.member.read.description' },
  { action: 'write', labelKey: 'apiKeys.permissions.member.write.label', descriptionKey: 'apiKeys.permissions.member.write.description' },
  { action: 'delete', labelKey: 'apiKeys.permissions.member.delete.label', descriptionKey: 'apiKeys.permissions.member.delete.description', isDangerous: true },
];

export const API_KEY_SCOPE_SECTIONS: Record<ApiKeyResource, ApiKeyScopeSection[]> = {
  trigger: [{ resource: 'trigger', options: triggerScopeOptions }],
  group: [{ resource: 'group', options: groupScopeOptions }],
  key: [{ resource: 'key', options: keyScopeOptions }],
  tenant: [
    { resource: 'tenant', titleKey: 'apiKeys.permissions.sections.organization', options: tenantScopeOptions },
    { resource: 'tenant:member', titleKey: 'apiKeys.permissions.sections.members', options: tenantMemberScopeOptions },
  ],
};

export const API_KEY_RESOURCES: { id: ApiKeyResource; labelKey: string }[] = [
  { id: 'trigger', labelKey: 'apiKeys.resources.trigger' },
  { id: 'group', labelKey: 'apiKeys.resources.group' },
  { id: 'key', labelKey: 'apiKeys.resources.key' },
  { id: 'tenant', labelKey: 'apiKeys.resources.tenant' },
];

export const DEFAULT_KEY_SCOPE_ACTIONS: Partial<Record<ApiKeyScopeResource, ApiKeyAction[]>> = {
  trigger: ['read', 'hit'],
};

// trigger:create applies to POST /triggers, which has no trigger id: the API only
// accepts the wildcard target for it, whatever target the draft picks.
export const scopeTarget = (resource: ApiKeyScopeResource, draft: ApiKeyScopeDraft, action?: ApiKeyAction): string => {
  if (resource === 'trigger') {
    if (action === 'create') return '*';
    return draft.triggerTarget === 'specific' && draft.triggerId ? draft.triggerId : '*';
  }
  if (resource === 'tenant' || resource === 'tenant:member') {
    return draft.tenantId || '*';
  }
  return '*';
};

export const buildApiKeyScopes = (draft: ApiKeyScopeDraft): string[] => {
  const scopes: string[] = [];

  Object.entries(draft.actions).forEach(([resource, actions]) => {
    const scopeResource = resource as ApiKeyScopeResource;
    actions?.forEach((action) => {
      scopes.push(`${scopeResource}:${action}:${scopeTarget(scopeResource, draft, action)}`);
    });
  });

  return Array.from(new Set(scopes)).sort();
};

export const countSelectedActions = (draft: ApiKeyScopeDraft): number =>
  Object.values(draft.actions).reduce((total, actions) => total + (actions?.length ?? 0), 0);

export const apiKeyScopeDraftErrors = (draft: ApiKeyScopeDraft): string[] => {
  const errors: string[] = [];

  if (countSelectedActions(draft) === 0) {
    errors.push('selectPermission');
  }

  if (draft.resource === 'trigger' && draft.triggerTarget === 'specific' && !draft.triggerId) {
    errors.push('selectTrigger');
  }

  const hasMemberActions = (draft.actions['tenant:member']?.length ?? 0) > 0;
  if (draft.resource === 'tenant') {
    if (draft.tenantTarget === 'specific' && !draft.tenantId) {
      errors.push('selectTenant');
    }
    if (hasMemberActions && !draft.tenantId) {
      errors.push('memberRequiresTenant');
    }
  }

  return errors;
};
