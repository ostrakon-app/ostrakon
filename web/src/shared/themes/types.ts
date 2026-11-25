export interface ThemeColors {
  primary: string;
  primaryHover: string;
  primaryFg: string;
  background: string;
  surface: string;
  surfaceElevated: string;
  surfaceHover: string;      // ← add
  border: string;
  borderStrong: string;
  borderHover: string;
  accentLive: string;
  brand: string;
  textPrimary: string;
  textSecondary: string;
  textMuted: string;
  error: string;
  warning: string;
  success: string;
  info: string;              // ← add
}

export interface Theme {
  id: 'dark' | 'light';
  name: string;
  category: 'dark' | 'light';
  colors: ThemeColors;
}
