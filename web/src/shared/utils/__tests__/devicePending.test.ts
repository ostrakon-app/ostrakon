import {
  DEVICE_PENDING_KEY,
  clearDevicePending,
  devicePendingPath,
  formatDeviceCode,
  isCompleteDeviceCode,
  hasDevicePending,
  markDevicePending,
} from '../devicePending';

afterEach(() => {
  sessionStorage.clear();
  vi.useRealTimers();
});

describe('device pending flag', () => {
  it('stays set until cleared and points at /device meanwhile', () => {
    expect(devicePendingPath()).toBeNull();
    markDevicePending();
    expect(hasDevicePending()).toBe(true);
    expect(hasDevicePending()).toBe(true);
    expect(devicePendingPath()).toBe('/device');
    clearDevicePending();
    expect(devicePendingPath()).toBeNull();
  });

  it('stores no code', () => {
    markDevicePending();
    expect(sessionStorage.getItem(DEVICE_PENDING_KEY)).not.toMatch(/[A-Z]{4}/);
  });

  it('expires after ten minutes', () => {
    vi.useFakeTimers();
    markDevicePending();
    vi.advanceTimersByTime(10 * 60 * 1000 + 1);
    expect(hasDevicePending()).toBe(false);
    expect(devicePendingPath()).toBeNull();
  });

  it('ignores a malformed entry', () => {
    sessionStorage.setItem(DEVICE_PENDING_KEY, 'not json');
    expect(hasDevicePending()).toBe(false);
    sessionStorage.setItem(DEVICE_PENDING_KEY, JSON.stringify({ at: 'x' }));
    expect(hasDevicePending()).toBe(false);
  });
});

describe('formatDeviceCode', () => {
  it.each([
    ['wdjbmjht', 'WDJB-MJHT'],
    ['wdjb mjht', 'WDJB-MJHT'],
    ['WDJB-MJHT', 'WDJB-MJHT'],
    ['wdj', 'WDJ'],
    ['wdjbm', 'WDJB-M'],
    ['wdjb-mjhtxyz', 'WDJB-MJHT'],
    ['12-34', ''],
    ['wdjb\tmjht\n', 'WDJB-MJHT'],
  ])('formats %j as %j', (raw, expected) => {
    expect(formatDeviceCode(raw)).toBe(expected);
  });

  it('knows a complete code', () => {
    expect(isCompleteDeviceCode('WDJB-MJHT')).toBe(true);
    expect(isCompleteDeviceCode('WDJB-MJH')).toBe(false);
    expect(isCompleteDeviceCode('AEIO-UAEI')).toBe(false);
  });
});
