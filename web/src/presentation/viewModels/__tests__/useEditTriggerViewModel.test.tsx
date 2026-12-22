import { act, renderHook } from '@testing-library/react';
import type { TriggerWithStats } from '@/domain/entities/Trigger';
import { useEditTriggerViewModel } from '../useEditTriggerViewModel';

const mocks = vi.hoisted(() => ({
  useTrigger: vi.fn(),
  mutateAsync: vi.fn(),
  toastError: vi.fn(),
}));

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: mocks.toastError } }));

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
    mocks.toastError.mockReset();
  });

  it('maps the public_triggers_disabled 403 to its own message', async () => {
    mocks.mutateAsync.mockRejectedValue(
      Object.assign(new Error('Public triggers are disabled'), {
        status: 403,
        data: { error: 'public_triggers_disabled' },
      }),
    );
    mocks.useTrigger.mockReturnValue({ data: buildTrigger('trigger-1', 'Deploys'), isLoading: false });
    const { result } = renderHook(() => useEditTriggerViewModel('trigger-1', { onSuccess: vi.fn() }));

    await act(async () => {
      await result.current.handleSubmit();
    });

    expect(mocks.toastError).toHaveBeenCalledWith('settings.visibility.disabledError');
  });

  it('submits visibility private for a legacy public trigger made private', async () => {
    mocks.mutateAsync.mockReset();
    mocks.mutateAsync.mockResolvedValue({});
    mocks.useTrigger.mockReturnValue({
      data: { ...buildTrigger('trigger-1', 'Deploys'), visibility: 'public' },
      isLoading: false,
    });
    const { result } = renderHook(() => useEditTriggerViewModel('trigger-1', { onSuccess: vi.fn() }));
    expect(result.current.isPublic).toBe(true);

    act(() => result.current.setIsPublic(false));
    await act(async () => {
      await result.current.handleSubmit();
    });

    expect(mocks.mutateAsync).toHaveBeenCalledWith(
      expect.objectContaining({ data: expect.objectContaining({ visibility: 'private' }) }),
    );
  });

  it('says that the slug is already taken on a 409 slug_exists', async () => {
    mocks.mutateAsync.mockRejectedValue(
      Object.assign(new Error('a trigger with this slug already exists'), {
        status: 409,
        data: { error: 'slug_exists' },
      }),
    );
    mocks.useTrigger.mockReturnValue({ data: buildTrigger('trigger-1', 'Deploys'), isLoading: false });
    const { result } = renderHook(() => useEditTriggerViewModel('trigger-1', { onSuccess: vi.fn() }));

    await act(async () => {
      await result.current.handleSubmit();
    });

    expect(mocks.toastError).toHaveBeenCalledWith('settings.general.slugTakenError');
  });

  it.each(['name_exists', 'stale_update'])(
    'keeps the generic message on a 409 %s',
    async (error) => {
      mocks.mutateAsync.mockRejectedValue(
        Object.assign(new Error('conflict'), { status: 409, data: { error } }),
      );
      mocks.useTrigger.mockReturnValue({ data: buildTrigger('trigger-1', 'Deploys'), isLoading: false });
      const { result } = renderHook(() => useEditTriggerViewModel('trigger-1', { onSuccess: vi.fn() }));

      await act(async () => {
        await result.current.handleSubmit();
      });

      expect(mocks.toastError).toHaveBeenCalledWith('settings.updateError');
    },
  );

  it('keeps the generic message for any other failure', async () => {
    mocks.mutateAsync.mockRejectedValue(new Error('boom'));
    mocks.useTrigger.mockReturnValue({ data: buildTrigger('trigger-1', 'Deploys'), isLoading: false });
    const { result } = renderHook(() => useEditTriggerViewModel('trigger-1', { onSuccess: vi.fn() }));

    await act(async () => {
      await result.current.handleSubmit();
    });

    expect(mocks.toastError).toHaveBeenCalledWith('settings.updateError');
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
