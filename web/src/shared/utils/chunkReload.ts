// After a deploy, a tab still on the old bundle requests hashed chunks that no
// longer exist. One automatic reload fetches the new index; the sessionStorage
// timestamp keeps a chunk that stays broken from looping.

const RELOAD_KEY = 'bc:chunk-reload-at';
export const RELOAD_WINDOW_MS = 10_000;

// Chromium, Firefox and Safari word the same dynamic-import failure differently.
const CHUNK_ERROR_PATTERN =
  /Failed to fetch dynamically imported module|error loading dynamically imported module|Importing a module script failed/i;

export function isChunkLoadError(error: unknown): boolean {
  const message = error instanceof Error ? error.message : typeof error === 'string' ? error : '';
  return CHUNK_ERROR_PATTERN.test(message);
}

/**
 * Reloads the page unless it already did within the last RELOAD_WINDOW_MS.
 * Returns whether a reload was triggered. When sessionStorage is unusable the
 * loop guard cannot work, so it never reloads.
 */
export function reloadOnceForStaleChunk(): boolean {
  try {
    const last = Number(window.sessionStorage.getItem(RELOAD_KEY));
    if (last && Date.now() - last < RELOAD_WINDOW_MS) return false;
    window.sessionStorage.setItem(RELOAD_KEY, String(Date.now()));
  } catch {
    return false;
  }
  window.location.reload();
  return true;
}

/** Handles Vite's `vite:preloadError`; call once at startup. Returns the cleanup. */
export function listenForPreloadErrors(): () => void {
  const onPreloadError = (event: Event) => {
    // Only swallow the error when the reload takes over; otherwise let it reach a boundary.
    if (reloadOnceForStaleChunk()) event.preventDefault();
  };
  window.addEventListener('vite:preloadError', onPreloadError);
  return () => window.removeEventListener('vite:preloadError', onPreloadError);
}
