import { canCreateInTenantRole, defaultWorkspaceId, resolveWorkspaceId } from '../workspace';

describe('defaultWorkspaceId', () => {
  it('is All for an account attached to an organization', () => {
    expect(defaultWorkspaceId(1)).toBe('all');
  });

  it('is Personal for an account without organization', () => {
    expect(defaultWorkspaceId(0)).toBe('personal');
  });
});

describe('resolveWorkspaceId', () => {
  it('applies the default while the user has not chosen', () => {
    expect(resolveWorkspaceId('personal', false, ['org-1'])).toBe('all');
    expect(resolveWorkspaceId('all', false, [])).toBe('personal');
  });

  it('keeps a valid choice over the default', () => {
    expect(resolveWorkspaceId('personal', true, ['org-1'])).toBe('personal');
    expect(resolveWorkspaceId('org-1', true, ['org-1'])).toBe('org-1');
    expect(resolveWorkspaceId('all', true, [])).toBe('all');
  });

  it('falls back to the default when the chosen organization is gone', () => {
    expect(resolveWorkspaceId('org-gone', true, ['org-1'])).toBe('all');
    expect(resolveWorkspaceId('org-gone', true, [])).toBe('personal');
  });
});

describe('canCreateInTenantRole', () => {
  it.each(['owner', 'admin', 'member'])('allows %s', (role) => {
    expect(canCreateInTenantRole(role)).toBe(true);
  });

  it('refuses a viewer and an unknown role', () => {
    expect(canCreateInTenantRole('viewer')).toBe(false);
    expect(canCreateInTenantRole(undefined)).toBe(false);
  });
});
