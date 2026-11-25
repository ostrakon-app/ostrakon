import {
  API_KEY_SCOPE_SECTIONS,
  buildApiKeyScopes,
  apiKeyScopeDraftErrors,
  type ApiKeyScopeDraft,
} from '../permissions';

const baseDraft: ApiKeyScopeDraft = {
  resource: 'trigger',
  actions: {},
  triggerTarget: 'all',
  tenantTarget: 'all',
};

describe('buildApiKeyScopes', () => {
  test('builds global trigger scopes with a * target', () => {
    const scopes = buildApiKeyScopes({
      ...baseDraft,
      actions: { trigger: ['read', 'hit'] },
    });

    expect(scopes).toEqual(['trigger:hit:*', 'trigger:read:*']);
  });

  test('builds per-trigger scopes with a specific target', () => {
    const scopes = buildApiKeyScopes({
      ...baseDraft,
      actions: { trigger: ['read', 'hit'] },
      triggerTarget: 'specific',
      triggerId: 'trigger-123',
    });

    expect(scopes).toEqual(['trigger:hit:trigger-123', 'trigger:read:trigger-123']);
  });

  test('builds group scopes with a * target', () => {
    const scopes = buildApiKeyScopes({
      ...baseDraft,
      resource: 'group',
      actions: { group: ['read', 'manage'] },
    });

    expect(scopes).toEqual(['group:manage:*', 'group:read:*']);
  });

  test('builds key management scopes', () => {
    const scopes = buildApiKeyScopes({
      ...baseDraft,
      resource: 'key',
      actions: { key: ['manage'] },
    });

    expect(scopes).toEqual(['key:manage:*']);
  });

  test('builds tenant scopes including the four-segment member scope', () => {
    const scopes = buildApiKeyScopes({
      ...baseDraft,
      resource: 'tenant',
      actions: { tenant: ['read'], 'tenant:member': ['write'] },
      tenantTarget: 'specific',
      tenantId: '2600',
    });

    expect(scopes).toEqual(['tenant:member:write:2600', 'tenant:read:2600']);
  });

  test('falls back to * when the tenant id is an empty string', () => {
    const scopes = buildApiKeyScopes({
      ...baseDraft,
      resource: 'tenant',
      actions: { tenant: ['read'] },
      tenantTarget: 'specific',
      tenantId: '',
    });

    expect(scopes).toEqual(['tenant:read:*']);
  });

  test('deduplicates repeated actions', () => {
    const scopes = buildApiKeyScopes({
      ...baseDraft,
      actions: { trigger: ['read', 'read', 'hit'] },
    });

    expect(scopes).toEqual(['trigger:hit:*', 'trigger:read:*']);
  });
});

describe('trigger create scope', () => {
  test('builds trigger:create:* alone', () => {
    expect(buildApiKeyScopes({ ...baseDraft, actions: { trigger: ['create'] } })).toEqual(['trigger:create:*']);
  });

  test('forces the * target for create on a specific trigger', () => {
    const scopes = buildApiKeyScopes({
      ...baseDraft,
      actions: { trigger: ['create', 'hit'] },
      triggerTarget: 'specific',
      triggerId: 'trigger-123',
    });

    expect(scopes).toEqual(['trigger:create:*', 'trigger:hit:trigger-123']);
  });

  test('lists create among the trigger scope options', () => {
    const actions = API_KEY_SCOPE_SECTIONS.trigger.flatMap((s) => s.options.map((o) => o.action));

    expect(actions).toContain('create');
  });
});

describe('apiKeyScopeDraftErrors', () => {
  test('requires at least one permission', () => {
    expect(apiKeyScopeDraftErrors(baseDraft)).toContain('selectPermission');
  });

  test('requires a trigger when targeting a specific trigger', () => {
    const errors = apiKeyScopeDraftErrors({
      ...baseDraft,
      actions: { trigger: ['hit'] },
      triggerTarget: 'specific',
    });

    expect(errors).toContain('selectTrigger');
  });

  test('requires a tenant for member scopes', () => {
    const errors = apiKeyScopeDraftErrors({
      ...baseDraft,
      resource: 'tenant',
      actions: { 'tenant:member': ['read'] },
      tenantTarget: 'all',
    });

    expect(errors).toContain('memberRequiresTenant');
  });

  test('requires a tenant when targeting a specific tenant', () => {
    const errors = apiKeyScopeDraftErrors({
      ...baseDraft,
      resource: 'tenant',
      actions: { tenant: ['read'] },
      tenantTarget: 'specific',
    });

    expect(errors).toContain('selectTenant');
  });

  test('accepts a complete trigger draft', () => {
    const errors = apiKeyScopeDraftErrors({
      ...baseDraft,
      actions: { trigger: ['read', 'hit'] },
    });

    expect(errors).toEqual([]);
  });
});
