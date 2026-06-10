import { useDateFormatStore } from '../dateFormatStore';

beforeEach(() => {
  useDateFormatStore.setState({ dateFormat: 'relative' });
  localStorage.clear();
});

describe('useDateFormatStore', () => {
  describe('initial state', () => {
    it('has relative as default format', () => {
      expect(useDateFormatStore.getState().dateFormat).toBe('relative');
    });
  });

  describe('setDateFormat', () => {
    it('sets format to absolute', () => {
      useDateFormatStore.getState().setDateFormat('absolute');
      expect(useDateFormatStore.getState().dateFormat).toBe('absolute');
    });

    it('sets format to iso', () => {
      useDateFormatStore.getState().setDateFormat('iso');
      expect(useDateFormatStore.getState().dateFormat).toBe('iso');
    });

    it('sets format back to relative', () => {
      useDateFormatStore.getState().setDateFormat('absolute');
      useDateFormatStore.getState().setDateFormat('relative');
      expect(useDateFormatStore.getState().dateFormat).toBe('relative');
    });
  });
});
