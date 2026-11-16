import { ownerFilterFromWorkspace, streamOwnerFromWorkspace } from '../ownerFilterFromWorkspace';

describe('ownerFilterFromWorkspace', () => {
  it('maps the personal workspace to the personal owner filter', () => {
    expect(ownerFilterFromWorkspace('personal')).toBe('personal');
  });

  it('maps a tenant workspace to the tenant:<id> owner filter', () => {
    expect(ownerFilterFromWorkspace('acme-123')).toBe('tenant:acme-123');
  });

  it('maps the All workspace to owner=all', () => {
    expect(ownerFilterFromWorkspace('all')).toBe('all');
  });
});

describe('streamOwnerFromWorkspace', () => {
  it('sends no owner filter for the All workspace (the stream rejects owner=all)', () => {
    expect(streamOwnerFromWorkspace('all')).toBeUndefined();
  });

  it('keeps the owner filter of a single workspace', () => {
    expect(streamOwnerFromWorkspace('personal')).toBe('personal');
    expect(streamOwnerFromWorkspace('acme-123')).toBe('tenant:acme-123');
  });
});
