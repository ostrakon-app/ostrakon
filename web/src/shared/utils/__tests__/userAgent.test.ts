import { formatUserAgent, parseUserAgent } from '../userAgent';

const CHROME_WIN =
  'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36';
const FIREFOX_LINUX = 'Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0';
const SAFARI_MAC =
  'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15';
const SAFARI_IOS =
  'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Version/17.0 Mobile/15E148 Safari/604.1';
const CHROME_ANDROID =
  'Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36';
const EDGE_WIN =
  'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36 Edg/120.0.0.0';

describe('parseUserAgent', () => {
  it.each([
    ['Chrome', CHROME_WIN, { browser: 'Chrome', os: 'Windows' }],
    ['Firefox', FIREFOX_LINUX, { browser: 'Firefox', os: 'Linux' }],
    ['Safari', SAFARI_MAC, { browser: 'Safari', os: 'macOS' }],
    ['Safari on iOS', SAFARI_IOS, { browser: 'Safari', os: 'iOS' }],
    ['Chrome on Android', CHROME_ANDROID, { browser: 'Chrome', os: 'Android' }],
    ['Edge (not Chrome)', EDGE_WIN, { browser: 'Edge', os: 'Windows' }],
    ['curl', 'curl/8.4.0', { browser: 'curl', os: '' }],
    ['the ostra CLI', 'ostra/0.9.0 (Linux; amd64)', { browser: 'ostra CLI', os: 'Linux' }],
  ])('parses %s', (_name, ua, expected) => {
    expect(parseUserAgent(ua)).toEqual(expected);
  });

  it('returns null for an unknown user agent', () => {
    expect(parseUserAgent('SomeCustomClient/1.0')).toBeNull();
  });
});

describe('formatUserAgent', () => {
  it('formats browser and OS', () => {
    expect(formatUserAgent(FIREFOX_LINUX, 'Unknown')).toBe('Firefox · Linux');
    expect(formatUserAgent(SAFARI_IOS, 'Unknown')).toBe('Safari · iOS');
  });

  it('omits the missing half', () => {
    expect(formatUserAgent('curl/8.4.0', 'Unknown')).toBe('curl');
  });

  it('falls back to the raw string when unrecognised', () => {
    expect(formatUserAgent('SomeCustomClient/1.0', 'Unknown')).toBe('SomeCustomClient/1.0');
  });

  it('uses the label for an empty user agent', () => {
    expect(formatUserAgent('', 'Unknown device')).toBe('Unknown device');
  });
});

describe('formatUserAgent for the ostra CLI', () => {
  it('labels the CLI whatever the system string looks like', () => {
    expect(formatUserAgent('ostra/0.9.0 (Linux; amd64)', 'Unknown')).toBe('ostra CLI · Linux');
    expect(formatUserAgent('ostra/0.9.0 (darwin; arm64)', 'Unknown')).toBe('ostra CLI');
  });

  it('does not take a browser UA that merely mentions ostra for the CLI', () => {
    expect(parseUserAgent('Mozilla/5.0 (X11; Linux x86_64) Firefox/133.0 ostra/1')?.browser).toBe('Firefox');
  });
});
