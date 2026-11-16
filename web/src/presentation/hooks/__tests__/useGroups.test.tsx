import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import { toast } from 'sonner';
import { groupApi } from '@/infrastructure/api/groupApi';
import { useWorkspaceStore } from '../../stores/workspaceStore';
import { useGroups } from '../useGroups';

vi.mock('@/infrastructure/api/groupApi', () => ({
  groupApi: {
    list: vi.fn(),
  },
}));

vi.mock('sonner', () => ({
  toast: { error: vi.fn() },
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string) => key,
    i18n: { language: 'en' },
  }),
}));

const createWrapper = () => {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
};

describe('useGroups', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useWorkspaceStore.getState().setActiveWorkspace('personal');
  });

  it('scopes the query to the active workspace owner', async () => {
    vi.mocked(groupApi.list).mockResolvedValue([]);
    useWorkspaceStore.getState().setActiveWorkspace('org-1');

    const { result } = renderHook(() => useGroups(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(groupApi.list).toHaveBeenCalledWith('tenant:org-1');
  });

  it('refetches when the workspace changes (new cache key)', async () => {
    vi.mocked(groupApi.list).mockResolvedValue([]);
    const { result } = renderHook(() => useGroups(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(groupApi.list).toHaveBeenCalledWith('personal');

    act(() => {
      useWorkspaceStore.getState().setActiveWorkspace('org-2');
    });

    await waitFor(() => expect(groupApi.list).toHaveBeenCalledWith('tenant:org-2'));
    expect(groupApi.list).toHaveBeenCalledTimes(2);
  });

  it('lists every workspace with owner=all in the All workspace', async () => {
    vi.mocked(groupApi.list).mockResolvedValue([]);
    useWorkspaceStore.getState().setActiveWorkspace('all');

    const { result } = renderHook(() => useGroups(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(groupApi.list).toHaveBeenCalledWith('all');
  });

  it('does not reset the workspace on a 403 in the All workspace', async () => {
    const forbidden = Object.assign(new Error('forbidden'), { status: 403 });
    vi.mocked(groupApi.list).mockRejectedValue(forbidden);
    useWorkspaceStore.getState().setActiveWorkspace('all');

    const { result } = renderHook(() => useGroups(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(toast.error).not.toHaveBeenCalled();
  });

  it('falls back to the default workspace on a 403', async () => {
    const forbidden = Object.assign(new Error('not a member of this tenant'), { status: 403 });
    vi.mocked(groupApi.list).mockImplementation((owner) =>
      owner === 'tenant:org-1' ? Promise.reject(forbidden) : Promise.resolve([]),
    );
    useWorkspaceStore.getState().setActiveWorkspace('org-1');

    const { result } = renderHook(() => useGroups(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data).toEqual([]);
    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe('all');
    expect(useWorkspaceStore.getState().chosen).toBe(false);
    expect(toast.error).toHaveBeenCalledWith('workspace.lostAccess');
    expect(toast.error).toHaveBeenCalledTimes(1);
  });
});
