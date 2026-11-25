export interface ThemeColors {
  primary: string;
  primaryHover: string;
  primaryFg: string;
  primaryText: string;
  background: string;
  surface: string;
  surfaceElevated: string;
  surfaceHover: string;
  border: string;
  borderStrong: string;
  borderHover: string;
  accentLive: string;
  textPrimary: string;
  textSecondary: string;
  textMuted: string;
  error: string;
  errorFg: string;
  warning: string;
  warningFg: string;
  success: string;
  info: string;
  chart1: string;
  chart2: string;
  chart3: string;
  chart4: string;
  chart5: string;
  chart6: string;
}

export interface Theme {
  id: 'dark' | 'light';
  name: string;
  category: 'dark' | 'light';
  colors: ThemeColors;
}
