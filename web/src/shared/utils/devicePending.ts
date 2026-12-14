// A device login code typed or opened while signed out waits here for the login
// to finish: PrivateRoute keeps no return path, and the code must not travel in
// a URL through the login page. sessionStorage dies with the tab.
export const DEVICE_PENDING_KEY = 'ostra.device.pending';

// The code lives 10 minutes on the API side, no use keeping it longer.
const DEVICE_PENDING_TTL_MS = 10 * 60 * 1000;

export function saveDevicePending(code: string): void {
  try {
    sessionStorage.setItem(DEVICE_PENDING_KEY, JSON.stringify({ code, at: Date.now() }));
  } catch {
    // Storage blocked: the user retypes the code after logging in.
  }
}

// Reads the waiting code without clearing it.
export function peekDevicePending(): string | null {
  try {
    const raw = sessionStorage.getItem(DEVICE_PENDING_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as { code?: unknown; at?: unknown };
    if (typeof parsed.code !== 'string' || typeof parsed.at !== 'number') return null;
    return Date.now() - parsed.at <= DEVICE_PENDING_TTL_MS ? parsed.code : null;
  } catch {
    return null;
  }
}

export function clearDevicePending(): void {
  try {
    sessionStorage.removeItem(DEVICE_PENDING_KEY);
  } catch {
    // See saveDevicePending.
  }
}

// Where a finished login goes first: the device page when a code is waiting.
export function devicePendingPath(): string | null {
  return peekDevicePending() ? '/device' : null;
}

// Typed input to XXXX-XXXX: letters only, upper case, hyphen after the fourth.
export function formatDeviceCode(raw: string): string {
  const letters = raw.toUpperCase().replace(/[^A-Z]/g, '').slice(0, 8);
  return letters.length > 4 ? `${letters.slice(0, 4)}-${letters.slice(4)}` : letters;
}

export function isCompleteDeviceCode(code: string): boolean {
  return /^[A-Z]{4}-[A-Z]{4}$/.test(code);
}
