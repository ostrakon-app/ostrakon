import { act, renderHook } from '@testing-library/react';
import { useWorkspaceStore } from '../../stores/workspaceStore';
import { useCreateTriggerViewModel } from '../useCreateTriggerViewModel';

const mocks = vi.hoisted(() => ({
  mutateAsync: vi.fn(),
}));

vi.mock('@/presentation/hooks/useTriggers', () => ({
  useCreateTrigger: () => ({ mutateAsync: mocks.mutateAsync, isPending: false }),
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
