import { ownerFilterFromWorkspace } from '../ownerFilterFromWorkspace';

describe('ownerFilterFromWorkspace', () => {
  it('maps the personal workspace to the personal owner filter', () => {
    expect(ownerFilterFromWorkspace('personal')).toBe('personal');
  });

  it('maps a tenant workspace to the tenant:<id> owner filter', () => {
    expect(ownerFilterFromWorkspace('acme-123')).toBe('tenant:acme-123');
  });
});
