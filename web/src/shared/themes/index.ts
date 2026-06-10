export * from './types';
export { applyTheme, generateThemeCSS } from './utils';
export { darkTheme } from './themes/default-dark';
export { lightTheme } from './themes/default-light';

import { darkTheme } from './themes/default-dark';
import { lightTheme } from './themes/default-light';
import type { Theme } from './types';

export const themes: Theme[] = [darkTheme, lightTheme];

export const getThemeById = (id: string): Theme | undefined =>
  themes.find((t) => t.id === id);

export const DEFAULT_THEME_ID = 'dark';
