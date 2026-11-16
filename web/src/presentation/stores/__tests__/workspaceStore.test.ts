import { useWorkspaceStore } from '../workspaceStore';

describe('workspaceStore', () => {
  beforeEach(() => {
    localStorage.clear();
    useWorkspaceStore.setState({ activeWorkspaceId: 'all', chosen: false });
  });

  it('starts on the All default, not chosen by the user', () => {
    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe('all');
    expect(useWorkspaceStore.getState().chosen).toBe(false);
  });

  it('marks the workspace as chosen when the user picks one', () => {
    useWorkspaceStore.getState().setActiveWorkspace('personal');

    expect(useWorkspaceStore.getState().chosen).toBe(true);
  });

  it('keeps a default fallback unchosen', () => {
    useWorkspaceStore.getState().setActiveWorkspace('org-1');
    useWorkspaceStore.getState().applyDefaultWorkspace('all');

    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe('all');
    expect(useWorkspaceStore.getState().chosen).toBe(false);
  });

  it('treats a selection persisted before v1 as a choice', async () => {
    localStorage.setItem(
      'bc-workspace',
      JSON.stringify({ state: { activeWorkspaceId: 'personal' }, version: 0 }),
    );

    await useWorkspaceStore.persist.rehydrate();

    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe('personal');
    expect(useWorkspaceStore.getState().chosen).toBe(true);
  });
});
