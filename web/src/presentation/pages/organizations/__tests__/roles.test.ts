import { assignableRoles, initialOf, isAdmin, isOwner } from '../roles';

describe('organization role helpers', () => {
  test('isOwner only matches owner', () => {
    expect(isOwner('owner')).toBe(true);
    expect(isOwner('admin')).toBe(false);
    expect(isOwner('member')).toBe(false);
    expect(isOwner('viewer')).toBe(false);
  });

  test('isAdmin matches owner and admin', () => {
    expect(isAdmin('owner')).toBe(true);
    expect(isAdmin('admin')).toBe(true);
    expect(isAdmin('member')).toBe(false);
    expect(isAdmin('viewer')).toBe(false);
  });

  test('assignableRoles follows the management hierarchy', () => {
    expect(assignableRoles('owner')).toEqual(['admin', 'member', 'viewer']);
    expect(assignableRoles('admin')).toEqual(['member', 'viewer']);
    expect(assignableRoles('member')).toEqual([]);
    expect(assignableRoles('viewer')).toEqual([]);
  });

  test('initialOf returns two uppercase characters with a fallback', () => {
    expect(initialOf('Acme Corp')).toBe('AC');
    expect(initialOf('2600')).toBe('26');
    expect(initialOf(undefined)).toBe('OR');
    expect(initialOf('--')).toBe('OR');
  });
});
