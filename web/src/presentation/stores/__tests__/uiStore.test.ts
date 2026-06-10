import { useUIStore } from '../uiStore';

beforeEach(() => {
  useUIStore.setState({ isMobileMenuOpen: false });
});

describe('useUIStore', () => {
  describe('initial state', () => {
    it('starts with mobile menu closed', () => {
      expect(useUIStore.getState().isMobileMenuOpen).toBe(false);
    });
  });

  describe('toggleMobileMenu', () => {
    it('toggles from closed to open', () => {
      useUIStore.getState().toggleMobileMenu();
      expect(useUIStore.getState().isMobileMenuOpen).toBe(true);
    });

    it('toggles from open to closed', () => {
      useUIStore.getState().toggleMobileMenu();
      useUIStore.getState().toggleMobileMenu();
      expect(useUIStore.getState().isMobileMenuOpen).toBe(false);
    });

    it('toggles multiple times', () => {
      useUIStore.getState().toggleMobileMenu();
      useUIStore.getState().toggleMobileMenu();
      useUIStore.getState().toggleMobileMenu();
      expect(useUIStore.getState().isMobileMenuOpen).toBe(true);
    });
  });

  describe('closeMobileMenu', () => {
    it('closes an open menu', () => {
      useUIStore.getState().toggleMobileMenu();
      expect(useUIStore.getState().isMobileMenuOpen).toBe(true);

      useUIStore.getState().closeMobileMenu();
      expect(useUIStore.getState().isMobileMenuOpen).toBe(false);
    });

    it('stays closed when already closed', () => {
      useUIStore.getState().closeMobileMenu();
      expect(useUIStore.getState().isMobileMenuOpen).toBe(false);
    });
  });
});
