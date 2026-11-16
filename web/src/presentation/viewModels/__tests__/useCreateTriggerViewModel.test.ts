import { act, renderHook } from '@testing-library/react';
import { useWorkspaceStore } from '../../stores/workspaceStore';
import { useCreateTriggerViewModel } from '../useCreateTriggerViewModel';

const mocks = vi.hoisted(() => ({
  mutateAsync: vi.fn(),
}));

vi.mock('@/presentation/hooks/useTriggers', () => ({
  useCreateTrigger: () => ({ mutateAsync: mocks.mutateAsync, isPending: false }),
}));

vi.mock('@/presentation/hooks/useTenants', () => ({
  useCreatableTenants: () => [{ id: 'org-1', name: 'Acme' }],
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock('sonner', () => ({ toast: { error: vi.fn() } }));

describe('useCreateTriggerViewModel', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.mutateAsync.mockResolvedValue({ id: 'trig-1' });
    useWorkspaceStore.getState().setActiveWorkspace('personal');
  });

  it('submits the personal workspace owner', async () => {
    const { result } = renderHook(() => useCreateTriggerViewModel());

    act(() => {
      result.current.setName('Deploys');
    });

    await act(async () => {
      await result.current.handleSubmit();
    });

    expect(mocks.mutateAsync).toHaveBeenCalledWith(expect.objectContaining({ owner: 'personal' }));
  });

  it('creates in Personal when the active workspace is All, never owner=all', async () => {
    useWorkspaceStore.getState().setActiveWorkspace('all');
    const { result } = renderHook(() => useCreateTriggerViewModel());

    act(() => {
      result.current.setName('Deploys');
    });
    await act(async () => {
      await result.current.handleSubmit();
    });

    expect(result.current.workspaceId).toBe('personal');
    expect(mocks.mutateAsync).toHaveBeenCalledWith(expect.objectContaining({ owner: 'personal' }));
  });

  it('creates in an organization picked from the All workspace and drops the group', async () => {
    useWorkspaceStore.getState().setActiveWorkspace('all');
    const { result } = renderHook(() => useCreateTriggerViewModel());

    act(() => {
      result.current.setName('Deploys');
      result.current.setGroupId('group-1');
    });
    act(() => {
      result.current.setWorkspaceId('org-1');
    });
    await act(async () => {
      await result.current.handleSubmit();
    });

    expect(mocks.mutateAsync).toHaveBeenCalledWith(
      expect.objectContaining({ owner: 'tenant:org-1', group_id: undefined }),
    );
  });

  it('submits the explicit visibility, private by default, without touching tags', async () => {
    const { result } = renderHook(() => useCreateTriggerViewModel());

    act(() => {
      result.current.setName('Deploys');
    });
    await act(async () => {
      await result.current.handleSubmit();
    });
    expect(mocks.mutateAsync).toHaveBeenLastCalledWith(
      expect.objectContaining({ visibility: 'private', tags: undefined }),
    );

    act(() => {
      result.current.setIsPublic(true);
      result.current.setAllowPublicEvents(true);
    });
    expect(result.current.tags).toEqual([]);
    await act(async () => {
      await result.current.handleSubmit();
    });
    expect(mocks.mutateAsync).toHaveBeenLastCalledWith(
      expect.objectContaining({ visibility: 'public', allow_public_events: true, tags: undefined }),
    );
  });

  it('resets allow_public_events when going back to private', () => {
    const { result } = renderHook(() => useCreateTriggerViewModel());

    act(() => {
      result.current.setIsPublic(true);
      result.current.setAllowPublicEvents(true);
    });
    expect(result.current.allowPublicEvents).toBe(true);

    act(() => {
      result.current.setIsPublic(false);
    });
    expect(result.current.allowPublicEvents).toBe(false);
  });

  it('submits the tenant workspace owner', async () => {
    useWorkspaceStore.getState().setActiveWorkspace('org-1');
    const { result } = renderHook(() => useCreateTriggerViewModel());

    act(() => {
      result.current.setName('Deploys');
    });

    await act(async () => {
      await result.current.handleSubmit();
    });

    expect(mocks.mutateAsync).toHaveBeenCalledWith(expect.objectContaining({ owner: 'tenant:org-1' }));
  });
});
