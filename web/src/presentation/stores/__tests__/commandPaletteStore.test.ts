import { useCommandPaletteStore } from '../commandPaletteStore';

beforeEach(() => {
  useCommandPaletteStore.setState({ isOpen: false });
});

describe('useCommandPaletteStore', () => {
  describe('initial state', () => {
    it('starts closed', () => {
      expect(useCommandPaletteStore.getState().isOpen).toBe(false);
    });
  });

  describe('open', () => {
    it('sets isOpen to true', () => {
      useCommandPaletteStore.getState().open();
      expect(useCommandPaletteStore.getState().isOpen).toBe(true);
    });

    it('stays open when called again', () => {
      useCommandPaletteStore.getState().open();
      useCommandPaletteStore.getState().open();
      expect(useCommandPaletteStore.getState().isOpen).toBe(true);
    });
  });

  describe('close', () => {
    it('sets isOpen to false', () => {
      useCommandPaletteStore.getState().open();
      useCommandPaletteStore.getState().close();
      expect(useCommandPaletteStore.getState().isOpen).toBe(false);
    });
  });

  describe('toggle', () => {
    it('toggles from closed to open', () => {
      useCommandPaletteStore.getState().toggle();
      expect(useCommandPaletteStore.getState().isOpen).toBe(true);
    });

    it('toggles from open to closed', () => {
      useCommandPaletteStore.getState().open();
      useCommandPaletteStore.getState().toggle();
      expect(useCommandPaletteStore.getState().isOpen).toBe(false);
    });

    it('toggles back and forth', () => {
      useCommandPaletteStore.getState().toggle();
      useCommandPaletteStore.getState().toggle();
      useCommandPaletteStore.getState().toggle();
      expect(useCommandPaletteStore.getState().isOpen).toBe(true);
    });
  });
});
