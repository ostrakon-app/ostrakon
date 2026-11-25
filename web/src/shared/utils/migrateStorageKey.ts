/**
 * Moves a localStorage entry from `legacyKey` to `key`, once, before a store hydrates.
 *
 * - The new key always wins: when it exists the legacy value is dropped untouched.
 * - `adopt` turns the legacy raw value into the value to store, or returns null when it is
 *   unusable. The default keeps the raw string as long as it parses as JSON, so a persisted
 *   state (an auth session included) is carried over exactly as it was.
 * - The legacy key is removed once the value was copied, or when it is unusable. If storage
 *   throws, the legacy key stays in place and nothing crashes.
 */
export const migrateLegacyStorageKey = (
  legacyKey: string,
  key: string,
  adopt: (raw: string) => string | null = (raw) => {
    JSON.parse(raw);
    return raw;
  },
): void => {
  try {
    const legacy = localStorage.getItem(legacyKey);
    if (legacy === null) return;
    if (localStorage.getItem(key) === null) {
      let value: string | null = null;
      try {
        value = adopt(legacy);
      } catch {
        // malformed legacy value: treated as unusable
      }
      if (value !== null) localStorage.setItem(key, value);
    }
    localStorage.removeItem(legacyKey);
  } catch {
    // storage unavailable or full: keep the legacy key, the store starts from its defaults
  }
};
