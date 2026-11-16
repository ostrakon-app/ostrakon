import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import type { TenantRole } from '@/domain/entities/Tenant';
import { tenantApi } from '@/infrastructure/api/tenantApi';
import { useWorkspaceStore } from '../../stores/workspaceStore';
import { useCreateWorkspace } from '../useCreateWorkspace';

vi.mock('@/infrastructure/api/tenantApi', () => ({
  tenantApi: { list: vi.fn(), get: vi.fn() },
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

const tenant = (id: string, role: TenantRole) => ({
  id,
  name: `Org ${id}`,
  slug: id,
  plan: 'pro',
  ownerId: 'acct-1',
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
  tenant('org-owner', 'owner'),
  tenant('org-admin', 'admin'),
  tenant('org-member', 'member'),
  tenant('org-viewer', 'viewer'),
];

describe('useCreateWorkspace', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(tenantApi.list).mockResolvedValue(orgs);
    vi.mocked(tenantApi.get).mockImplementation((id) =>
      Promise.resolve(orgs.find((org) => org.id === id)!),
    );
    useWorkspaceStore.setState({ activeWorkspaceId: 'all', chosen: true });
  });

  it('offers Personal and the organizations where the role can create, never a viewer one', async () => {
    const { result } = renderHook(() => useCreateWorkspace(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.options).toHaveLength(4));
    expect(result.current.options.map((option) => option.value)).toEqual([
      'personal',
      'org-owner',
      'org-admin',
      'org-member',
    ]);
  });

  it('reads every role from the single tenant list, without a request per organization', async () => {
    const { result } = renderHook(() => useCreateWorkspace(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.options).toHaveLength(4));
    expect(tenantApi.list).toHaveBeenCalledTimes(1);
    expect(tenantApi.get).not.toHaveBeenCalled();
  });

  it('prefills Personal from the All workspace and yields a concrete owner', async () => {
    const { result } = renderHook(() => useCreateWorkspace(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.options).toHaveLength(4));
    expect(result.current.workspaceId).toBe('personal');
    expect(result.current.owner).toBe('personal');
  });

  it('prefills the active organization when it allows creation', async () => {
    useWorkspaceStore.setState({ activeWorkspaceId: 'org-admin', chosen: true });
    const { result } = renderHook(() => useCreateWorkspace(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.options).toHaveLength(4));
    expect(result.current.workspaceId).toBe('org-admin');
    expect(result.current.owner).toBe('tenant:org-admin');
  });

  it('falls back to Personal when the active organization is a viewer one', async () => {
    useWorkspaceStore.setState({ activeWorkspaceId: 'org-viewer', chosen: true });
    const { result } = renderHook(() => useCreateWorkspace(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.options).toHaveLength(4));
    expect(result.current.workspaceId).toBe('personal');
  });

  it('keeps the picked organization until reset', async () => {
    const { result } = renderHook(() => useCreateWorkspace(), { wrapper: createWrapper() });
    await waitFor(() => expect(result.current.options).toHaveLength(4));

    act(() => result.current.setWorkspaceId('org-member'));
    expect(result.current.owner).toBe('tenant:org-member');

    act(() => result.current.reset());
    expect(result.current.owner).toBe('personal');
  });
});
