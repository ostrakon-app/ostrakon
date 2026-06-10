import { useCreateTriggerModalStore } from '../createTriggerModalStore';

beforeEach(() => {
  useCreateTriggerModalStore.setState({ isOpen: false });
});

describe('useCreateTriggerModalStore', () => {
  describe('initial state', () => {
    it('starts closed', () => {
      expect(useCreateTriggerModalStore.getState().isOpen).toBe(false);
    });
  });

  describe('open', () => {
    it('sets isOpen to true', () => {
      useCreateTriggerModalStore.getState().open();
      expect(useCreateTriggerModalStore.getState().isOpen).toBe(true);
    });
  });

  describe('close', () => {
    it('sets isOpen to false after opening', () => {
      useCreateTriggerModalStore.getState().open();
      expect(useCreateTriggerModalStore.getState().isOpen).toBe(true);

      useCreateTriggerModalStore.getState().close();
      expect(useCreateTriggerModalStore.getState().isOpen).toBe(false);
    });

    it('stays closed when called from closed state', () => {
      useCreateTriggerModalStore.getState().close();
      expect(useCreateTriggerModalStore.getState().isOpen).toBe(false);
    });
  });
});
