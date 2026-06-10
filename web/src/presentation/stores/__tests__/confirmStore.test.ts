import { useConfirmStore } from '../confirmStore';

beforeEach(() => {
  useConfirmStore.setState({
    isOpen: false,
    options: null,
    onConfirm: null,
    onCancel: null,
  });
});

describe('useConfirmStore', () => {
  describe('initial state', () => {
    it('starts closed with no options', () => {
      const state = useConfirmStore.getState();
      expect(state.isOpen).toBe(false);
      expect(state.options).toBeNull();
      expect(state.onConfirm).toBeNull();
      expect(state.onCancel).toBeNull();
    });
  });

  describe('show', () => {
    it('opens the dialog and sets options', async () => {
      const promise = useConfirmStore.getState().show({
        title: 'Delete?',
        message: 'This cannot be undone.',
      });

      const state = useConfirmStore.getState();
      expect(state.isOpen).toBe(true);
      expect(state.options?.title).toBe('Delete?');
      expect(state.options?.message).toBe('This cannot be undone.');

      // Resolve the promise so it doesn't leak
      state.onConfirm!();
      await promise;
    });

    it('accepts optional fields', async () => {
      const promise = useConfirmStore.getState().show({
        title: 'Confirm',
        message: 'Are you sure?',
        confirmText: 'Yes',
        cancelText: 'No',
        variant: 'danger',
      });

      const state = useConfirmStore.getState();
      expect(state.options?.confirmText).toBe('Yes');
      expect(state.options?.cancelText).toBe('No');
      expect(state.options?.variant).toBe('danger');

      state.onConfirm!();
      await promise;
    });

    it('resolves true when confirmed', async () => {
      const promise = useConfirmStore.getState().show({
        title: 'Test',
        message: 'Msg',
      });

      useConfirmStore.getState().onConfirm!();
      const result = await promise;

      expect(result).toBe(true);
    });

    it('resolves false when cancelled', async () => {
      const promise = useConfirmStore.getState().show({
        title: 'Test',
        message: 'Msg',
      });

      useConfirmStore.getState().onCancel!();
      const result = await promise;

      expect(result).toBe(false);
    });

    it('resets state after confirm', async () => {
      const promise = useConfirmStore.getState().show({
        title: 'Test',
        message: 'Msg',
      });

      useConfirmStore.getState().onConfirm!();
      await promise;

      const state = useConfirmStore.getState();
      expect(state.isOpen).toBe(false);
      expect(state.options).toBeNull();
      expect(state.onConfirm).toBeNull();
      expect(state.onCancel).toBeNull();
    });

    it('resets state after cancel', async () => {
      const promise = useConfirmStore.getState().show({
        title: 'Test',
        message: 'Msg',
      });

      useConfirmStore.getState().onCancel!();
      await promise;

      const state = useConfirmStore.getState();
      expect(state.isOpen).toBe(false);
      expect(state.options).toBeNull();
    });
  });

  describe('close', () => {
    it('calls onCancel when dialog is open', async () => {
      const promise = useConfirmStore.getState().show({
        title: 'Test',
        message: 'Msg',
      });

      useConfirmStore.getState().close();
      const result = await promise;

      expect(result).toBe(false);
    });

    it('does nothing when no dialog is open', () => {
      expect(() => useConfirmStore.getState().close()).not.toThrow();
    });
  });
});
