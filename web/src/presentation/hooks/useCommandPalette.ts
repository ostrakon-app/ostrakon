import { useCommandPaletteStore } from '../stores/commandPaletteStore';

export const useCommandPalette = () => {
  const { isOpen, open, close, toggle } = useCommandPaletteStore();
  return { isOpen, open, close, toggle };
};
