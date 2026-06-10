import { act, renderHook } from '@testing-library/react';
import { useConfirm } from '../useConfirm';
import { useConfirmStore } from '../../stores/confirmStore';

describe('useConfirm', () => {
  beforeEach(() => {
    useConfirmStore.setState({
      isOpen: false,
      options: null,
      onConfirm: null,
      onCancel: null,
    });
  });

  it('returns a confirm function from the store', () => {
    const { result } = renderHook(() => useConfirm());
    expect(typeof result.current.confirm).toBe('function');
  });

  it('confirm resolves true when onConfirm is called', async () => {
    const { result } = renderHook(() => useConfirm());

    const confirmPromise = result.current.confirm({
      title: 'Delete?',
      message: 'Are you sure?',
    });

    // The store sets onConfirm when show is called, trigger it
    const state = useConfirmStore.getState();
    act(() => {
      state.onConfirm?.();
    });

    await expect(confirmPromise).resolves.toBe(true);
  });

  it('confirm resolves false when onCancel is called', async () => {
    const { result } = renderHook(() => useConfirm());

    const confirmPromise = result.current.confirm({
      title: 'Delete?',
      message: 'Are you sure?',
    });

    const state = useConfirmStore.getState();
    act(() => {
      state.onCancel?.();
    });

    await expect(confirmPromise).resolves.toBe(false);
  });

  it('confirm updates store state with options', () => {
    const { result } = renderHook(() => useConfirm());

    const options = {
      title: 'Confirm action',
      message: 'Do you want to proceed?',
      confirmText: 'Yes',
      cancelText: 'No',
      variant: 'danger' as const,
    };

    result.current.confirm(options);

    const state = useConfirmStore.getState();
    expect(state.isOpen).toBe(true);
    expect(state.options).toEqual(options);
  });
});
