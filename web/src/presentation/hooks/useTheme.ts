import { themes, getThemeById } from '@/shared/themes';
import { useThemeStore } from '../stores/themeStore';

export const useTheme = () => {
  const { themeId, setTheme } = useThemeStore();

  const currentTheme = getThemeById(themeId);

  return {
    currentTheme,
    themeId,
    setTheme,
    availableThemes: themes,
  };
};
