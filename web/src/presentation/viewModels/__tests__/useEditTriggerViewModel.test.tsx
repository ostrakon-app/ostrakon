import { act, renderHook } from '@testing-library/react';
import type { TriggerWithStats } from '@/domain/entities/Trigger';
import { useEditTriggerViewModel } from '../useEditTriggerViewModel';

const mocks = vi.hoisted(() => ({
  useTrigger: vi.fn(),
  mutateAsync: vi.fn(),
}));

vi.mock('@/presentation/hooks/useTriggers', () => ({
  useTrigger: mocks.useTrigger,
  useUpdateTrigger: () => ({ mutateAsync: mocks.mutateAsync, isPending: false }),
}));

vi.mock('react-router-dom', () => ({
  useNavigate: () => vi.fn(),
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

const buildTrigger = (id: string, name: string): TriggerWithStats => ({
  id,
  name,
  slug: null,
  color: null,
  tags: [],
  accountId: 'acc-1',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'click',
  maxBatchSize: null,
  totalEvents: 0,
  groupId: null,
  count: 0,
  trend: [],
  buckets: [],
  totalTriggers: '0',
  colorClass: '',
  bgClass: '',
  strokeColor: '',
  icon: '',
});

describe('useEditTriggerViewModel', () => {
  beforeEach(() => {
    mocks.useTrigger.mockReset();
  });

  it('re-initializes the form when the trigger id changes', () => {
    mocks.useTrigger.mockReturnValue({
      data: buildTrigger('trigger-1', 'Deploys'),
      isLoading: false,
    });

    const { result, rerender } = renderHook(
      ({ triggerId }: { triggerId: string }) => useEditTriggerViewModel(triggerId),
      { initialProps: { triggerId: 'trigger-1' } }
    );

    expect(result.current.name).toBe('Deploys');

    mocks.useTrigger.mockReturnValue({
      data: buildTrigger('trigger-2', 'Backups'),
      isLoading: false,
    });
    rerender({ triggerId: 'trigger-2' });

    expect(result.current.name).toBe('Backups');
  });

  it('reads visibility from the field, not the public tag', () => {
    mocks.useTrigger.mockReturnValue({
      data: { ...buildTrigger('trigger-1', 'Deploys'), tags: ['public'], visibility: 'private' },
      isLoading: false,
    });
    const { result } = renderHook(() => useEditTriggerViewModel('trigger-1'));
    expect(result.current.isPublic).toBe(false);
    expect(result.current.tags).toEqual(['public']);

    mocks.useTrigger.mockReturnValue({
      data: { ...buildTrigger('trigger-2', 'Backups'), tags: [], visibility: 'public' },
      isLoading: false,
    });
    const second = renderHook(() => useEditTriggerViewModel('trigger-2'));
    expect(second.result.current.isPublic).toBe(true);
    expect(second.result.current.tags).toEqual([]);
  });

  it('sends visibility and resets public events when switched to private', async () => {
    mocks.mutateAsync.mockResolvedValue({});
    mocks.useTrigger.mockReturnValue({
      data: { ...buildTrigger('trigger-1', 'Deploys'), visibility: 'public', allowPublicEvents: true },
      isLoading: false,
    });
    const { result } = renderHook(() => useEditTriggerViewModel('trigger-1', { onSuccess: vi.fn() }));
    expect(result.current.isPublic).toBe(true);
    expect(result.current.allowPublicEvents).toBe(true);

    act(() => {
      result.current.setIsPublic(false);
    });
    expect(result.current.allowPublicEvents).toBe(false);

    await act(async () => {
      await result.current.handleSubmit();
    });
    expect(mocks.mutateAsync).toHaveBeenCalledWith({
      id: 'trigger-1',
      data: expect.objectContaining({ visibility: 'private', allow_public_events: false, tags: [] }),
    });
  });

  it('keeps the form unsubmittable while the previous trigger is still displayed', () => {
    mocks.useTrigger.mockReturnValue({
      data: buildTrigger('trigger-1', 'Deploys'),
      isLoading: false,
    });

    const { result, rerender } = renderHook(
      ({ triggerId }: { triggerId: string }) => useEditTriggerViewModel(triggerId),
      { initialProps: { triggerId: 'trigger-1' } }
    );

    expect(result.current.canSubmit).toBe(true);

    // `useTrigger` keeps the previous data while the next trigger loads.
    rerender({ triggerId: 'trigger-2' });

    expect(result.current.canSubmit).toBe(false);

    mocks.useTrigger.mockReturnValue({
      data: buildTrigger('trigger-2', 'Backups'),
      isLoading: false,
    });
    rerender({ triggerId: 'trigger-2' });

    expect(result.current.canSubmit).toBe(true);
  });
});
