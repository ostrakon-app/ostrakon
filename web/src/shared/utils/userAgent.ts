// Minimal user agent parser: "Firefox on Linux". Falls back to the raw string.
// Order matters: Edge/Opera announce Chrome, Chrome announces Safari.
const BROWSERS: Array<[RegExp, string]> = [
  [/Edg(?:e|A|iOS)?\//, 'Edge'],
  [/OPR\/|Opera/, 'Opera'],
  [/Firefox\/|FxiOS\//, 'Firefox'],
  [/Chrome\/|CriOS\//, 'Chrome'],
  [/Safari\//, 'Safari'],
  [/curl\//, 'curl'],
  [/^ostra\//, 'ostra CLI'],
];

// Mobile systems first: Android UAs contain "Linux", iOS UAs contain "Mac OS X".
const SYSTEMS: Array<[RegExp, string]> = [
  [/Android/, 'Android'],
  [/iPhone|iPad|iPod/, 'iOS'],
  [/Windows/, 'Windows'],
  [/Mac OS X|Macintosh/, 'macOS'],
  [/CrOS/, 'ChromeOS'],
  [/Linux|X11/, 'Linux'],
];

export function parseUserAgent(userAgent: string): { browser: string; os: string } | null {
  const browser = BROWSERS.find(([re]) => re.test(userAgent))?.[1];
  const os = SYSTEMS.find(([re]) => re.test(userAgent))?.[1];
  if (!browser && !os) return null;
  return { browser: browser ?? '', os: os ?? '' };
}

export function formatUserAgent(userAgent: string, unknownLabel: string): string {
  if (!userAgent) return unknownLabel;
  const parsed = parseUserAgent(userAgent);
  if (!parsed) return userAgent;
  return [parsed.browser, parsed.os].filter(Boolean).join(' · ');
}
