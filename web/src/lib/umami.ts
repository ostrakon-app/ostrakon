declare global {
  interface Window {
    umami?: {
      track: (name: string, data?: Record<string, string | number | boolean>) => void;
    };
  }
}

export const events = {
  signup: 'signup',
  login: 'login',
  logout: 'logout',
  triggerCreate: 'trigger-create',
  triggerDelete: 'trigger-delete',
  triggerFire: 'trigger-fire',
  triggerShare: 'trigger-share',
  groupCreate: 'group-create',
  apiKeyCreate: 'api-key-create',
  passwordChange: 'password-change',
  invitationAccept: 'invitation-accept',
  themeChange: 'theme-change',
  langChange: 'lang-change',
  exploreSearch: 'explore-search',
  cmdPaletteOpen: 'cmd-palette-open',
  ctaGetStarted: 'cta-get-started',
  ctaSignIn: 'cta-sign-in',
  timeRangeChange: 'time-range-change',
  chartTypeChange: 'chart-type-change',
} as const;

export function track(name: string, data?: Record<string, string | number | boolean>) {
  window.umami?.track(name, data);
}
