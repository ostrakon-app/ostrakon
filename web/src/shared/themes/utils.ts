import type { Theme } from './types';

export function applyTheme(theme: Theme): void {
  const root = document.documentElement;
  if (theme.category === 'light') {
    root.dataset.theme = 'light';
  } else {
    delete root.dataset.theme;
  }
}

export function generateThemeCSS(_theme: Theme): string {
  return '';
}
