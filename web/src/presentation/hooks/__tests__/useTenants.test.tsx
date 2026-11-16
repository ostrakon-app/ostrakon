import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import type { TenantRole } from '@/domain/entities/Tenant';
import { tenantApi } from '@/infrastructure/api/tenantApi';
import { useTenantRoles, useTenantsOverview } from '../useTenants';

vi.mock('@/infrastructure/api/tenantApi', () => ({
  tenantApi: { list: vi.fn(), get: vi.fn(), listMembers: vi.fn() },
}));

const tenant = (id: string, role: TenantRole) => ({
  id,
  name: `Org ${id}`,
  slug: id,
  plan: 'pro',
  ownerId: 'acct-1',
  triggerCount: 2,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
  role,
});

const createWrapper = () => {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
};

const orgs = [
  tenant('org-1', 'owner'),
  tenant('org-2', 'admin'),
  tenant('org-3', 'member'),
  tenant('org-4', 'viewer'),
];

describe('useTenants role sources', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(tenantApi.list).mockResolvedValue(orgs);
    vi.mocked(tenantApi.listMembers).mockResolvedValue([]);
  });

  it('useTenantRoles yields every role from one list request', async () => {
    const { result } = renderHook(() => useTenantRoles(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current['org-4']).toBe('viewer'));
    expect(result.current).toEqual({
      'org-1': 'owner',
      'org-2': 'admin',
      'org-3': 'member',
      'org-4': 'viewer',
    });
    expect(tenantApi.list).toHaveBeenCalledTimes(1);
    expect(tenantApi.get).not.toHaveBeenCalled();
  });

  it('useTenantsOverview takes the role from the list and only fetches members per tenant', async () => {
    const { result } = renderHook(() => useTenantsOverview(), { wrapper: createWrapper() });

    await waitFor(() =>
      expect(result.current.overview.map((o) => o.role)).toEqual([
        'owner',
        'admin',
        'member',
        'viewer',
      ]),
    );
    await waitFor(() => expect(tenantApi.listMembers).toHaveBeenCalledTimes(4));
    expect(tenantApi.list).toHaveBeenCalledTimes(1);
    expect(tenantApi.get).not.toHaveBeenCalled();
  });
});
