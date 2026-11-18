import {
  RELOAD_WINDOW_MS,
  isChunkLoadError,
  listenForPreloadErrors,
  reloadOnceForStaleChunk,
} from '../chunkReload';

const reload = vi.fn();
const realLocation = window.location;
const realStorage = window.sessionStorage;

describe('chunkReload', () => {
  beforeEach(() => {
    reload.mockClear();
    window.sessionStorage.clear();
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { ...realLocation, reload },
    });
  });

  afterEach(() => {
    Object.defineProperty(window, 'location', { configurable: true, value: realLocation });
    Object.defineProperty(window, 'sessionStorage', { configurable: true, value: realStorage });
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it.each([
    'Failed to fetch dynamically imported module: https://x/a.js',
    'error loading dynamically imported module: https://x/a.js',
    'Importing a module script failed.',
  ])('recognises %s', (message) => {
    expect(isChunkLoadError(new TypeError(message))).toBe(true);
  });

  it('ignores other errors', () => {
    expect(isChunkLoadError(new Error('landing exploded'))).toBe(false);
    expect(isChunkLoadError(undefined)).toBe(false);
  });

  it('reloads once, then refuses inside the window', () => {
    expect(reloadOnceForStaleChunk()).toBe(true);
    expect(reloadOnceForStaleChunk()).toBe(false);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('reloads again once the window has passed', () => {
    vi.useFakeTimers();
    expect(reloadOnceForStaleChunk()).toBe(true);
    vi.advanceTimersByTime(RELOAD_WINDOW_MS + 1);
    expect(reloadOnceForStaleChunk()).toBe(true);
    expect(reload).toHaveBeenCalledTimes(2);
  });

  // jsdom's Storage turns method assignment into stored keys, so swap the whole object.
  const stubStorage = (storage: Partial<Storage> | (() => never)) =>
    Object.defineProperty(window, 'sessionStorage', {
      configurable: true,
      get: typeof storage === 'function' ? storage : () => storage,
    });
  const denied = () => {
    throw new Error('denied');
  };

  it.each([
    ['getItem throws', { getItem: denied, setItem: vi.fn() }],
    ['setItem throws', { getItem: () => null, setItem: denied }],
    ['access itself throws', denied],
  ])('never reloads when sessionStorage %s', (_name, storage) => {
    stubStorage(storage as Partial<Storage> | (() => never));
    expect(reloadOnceForStaleChunk()).toBe(false);
    expect(reload).not.toHaveBeenCalled();
  });

  it('reloads on vite:preloadError and prevents the default throw', () => {
    const stop = listenForPreloadErrors();
    const first = new Event('vite:preloadError', { cancelable: true });
    window.dispatchEvent(first);
    expect(first.defaultPrevented).toBe(true);
    expect(reload).toHaveBeenCalledTimes(1);

    const second = new Event('vite:preloadError', { cancelable: true });
    window.dispatchEvent(second);
    expect(second.defaultPrevented).toBe(false);
    expect(reload).toHaveBeenCalledTimes(1);
    stop();
  });
});
