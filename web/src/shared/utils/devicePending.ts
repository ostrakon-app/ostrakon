// A visitor who reached the device page while signed out is sent back to it after
// the login. Only a flag is kept, never the code: the user pastes the code again
// once logged in. sessionStorage dies with the tab.
export const DEVICE_PENDING_KEY = 'ostra.device.pending';

// The code lives 10 minutes on the API side, no use keeping the flag longer.
const DEVICE_PENDING_TTL_MS = 10 * 60 * 1000;

export function markDevicePending(): void {
  try {
    sessionStorage.setItem(DEVICE_PENDING_KEY, JSON.stringify({ at: Date.now() }));
  } catch {
    // Storage blocked: the user reopens the page after logging in.
  }
}

export function hasDevicePending(): boolean {
  try {
    const raw = sessionStorage.getItem(DEVICE_PENDING_KEY);
    if (!raw) return false;
    const parsed = JSON.parse(raw) as { at?: unknown };
    return typeof parsed.at === 'number' && Date.now() - parsed.at <= DEVICE_PENDING_TTL_MS;
  } catch {
    return false;
  }
}

export function clearDevicePending(): void {
  try {
    sessionStorage.removeItem(DEVICE_PENDING_KEY);
  } catch {
    // See markDevicePending.
  }
}

// Where a finished login goes first: the device page when the flag is set.
export function devicePendingPath(): string | null {
  return hasDevicePending() ? '/device' : null;
}

// Typed or pasted input to XXXX-XXXX: letters only, upper case, hyphen after the fourth.
export function formatDeviceCode(raw: string): string {
  const letters = raw.toUpperCase().replace(/[^A-Z]/g, '').slice(0, 8);
  return letters.length > 4 ? `${letters.slice(0, 4)}-${letters.slice(4)}` : letters;
}

export function isCompleteDeviceCode(code: string): boolean {
  return /^[BCDFGHJKLMNPQRSTVWXZ]{4}-[BCDFGHJKLMNPQRSTVWXZ]{4}$/.test(code);
}
