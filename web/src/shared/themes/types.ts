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
  chart1Text: string;
  chart2Text: string;
  chart3Text: string;
  chart4Text: string;
  chart5Text: string;
  chart6Text: string;
  chart1Fg: string;
  chart2Fg: string;
  chart3Fg: string;
  chart4Fg: string;
  chart5Fg: string;
  chart6Fg: string;
  codeKeyword: string;
  codeString: string;
  codeFunction: string;
  codeNumber: string;
  codeProperty: string;
  codeFlag: string;
  codeVariable: string;
}

export interface Theme {
  id: 'dark' | 'light';
  name: string;
  category: 'dark' | 'light';
  colors: ThemeColors;
}
