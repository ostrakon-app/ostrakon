import {
  DEVICE_PENDING_KEY,
  clearDevicePending,
  devicePendingPath,
  formatDeviceCode,
  isCompleteDeviceCode,
  peekDevicePending,
  saveDevicePending,
} from '../devicePending';

afterEach(() => {
  sessionStorage.clear();
  vi.useRealTimers();
});

describe('device pending code', () => {
  it('keeps a code until it is cleared and points at /device meanwhile', () => {
    expect(devicePendingPath()).toBeNull();
    saveDevicePending('WDJB-MJHT');
    expect(peekDevicePending()).toBe('WDJB-MJHT');
    expect(peekDevicePending()).toBe('WDJB-MJHT');
    expect(devicePendingPath()).toBe('/device');
    clearDevicePending();
    expect(devicePendingPath()).toBeNull();
  });

  it('drops a code older than ten minutes', () => {
    vi.useFakeTimers();
    saveDevicePending('WDJB-MJHT');
    vi.advanceTimersByTime(10 * 60 * 1000 + 1);
    expect(peekDevicePending()).toBeNull();
    expect(devicePendingPath()).toBeNull();
  });

  it('ignores a malformed entry', () => {
    sessionStorage.setItem(DEVICE_PENDING_KEY, 'not json');
    expect(peekDevicePending()).toBeNull();
    sessionStorage.setItem(DEVICE_PENDING_KEY, JSON.stringify({ code: 1, at: 'x' }));
    expect(peekDevicePending()).toBeNull();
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
  ])('formats %j as %j', (raw, expected) => {
    expect(formatDeviceCode(raw)).toBe(expected);
  });

  it('knows a complete code', () => {
    expect(isCompleteDeviceCode('WDJB-MJHT')).toBe(true);
    expect(isCompleteDeviceCode('WDJB-MJH')).toBe(false);
  });
});
