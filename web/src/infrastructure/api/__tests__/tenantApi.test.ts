import { describe, it, expect, vi, beforeEach } from 'vitest';
import { httpClient } from '../httpClient';
import { tenantApi } from '../tenantApi';

vi.mock('../httpClient', () => ({
  httpClient: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    patch: vi.fn(),
    delete: vi.fn(),
  },
}));

const mockGet = httpClient.get as ReturnType<typeof vi.fn>;

beforeEach(() => {
  vi.clearAllMocks();
});

describe('tenantApi display name', () => {
  it('maps display_name of a member to name, absent when the account set none', async () => {
    mockGet.mockResolvedValue([
      { id: 'm1', tenant_id: 't1', account_id: 'a1', role: 'owner', joined_at: '2026-01-01T00:00:00Z', display_name: 'Alice' },
      { id: 'm2', tenant_id: 't1', account_id: 'a2', role: 'member', joined_at: '2026-01-02T00:00:00Z' },
    ]);

    const members = await tenantApi.listMembers('t1');

    expect(mockGet).toHaveBeenCalledWith('/tenants/t1/members');
    expect(members[0].name).toBe('Alice');
    expect(members[1].name).toBeUndefined();
  });

  it('maps inviter_display_name of an invitation preview', async () => {
    mockGet.mockResolvedValue({
      tenant_id: 't1',
      tenant_name: 'Acme',
      tenant_slug: 'acme',
      role: 'member',
      expires_at: '2026-02-01T00:00:00Z',
      inviter_display_name: 'Alice',
    });

    const preview = await tenantApi.previewInvitation('tok');

    expect(preview.inviterDisplayName).toBe('Alice');
  });

  it('leaves inviterDisplayName undefined when the inviter set none', async () => {
    mockGet.mockResolvedValue({
      tenant_id: 't1',
      tenant_name: 'Acme',
      tenant_slug: 'acme',
      role: 'member',
      expires_at: '2026-02-01T00:00:00Z',
    });

    const preview = await tenantApi.previewInvitation('tok');

    expect(preview.inviterDisplayName).toBeUndefined();
  });
});
