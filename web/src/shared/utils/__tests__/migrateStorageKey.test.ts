import { migrateLegacyStorageKey } from '../migrateStorageKey';

describe('migrateLegacyStorageKey', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it('copies the legacy value as is and removes the legacy key', () => {
    const raw = '{"state":{"a":1},"version":0}';
    localStorage.setItem('bc-x', raw);

    migrateLegacyStorageKey('bc-x', 'os-x');

    expect(localStorage.getItem('os-x')).toBe(raw);
    expect(localStorage.getItem('bc-x')).toBeNull();
  });

  it('does nothing when there is no legacy key', () => {
    localStorage.setItem('os-x', '{"state":{}}');

    migrateLegacyStorageKey('bc-x', 'os-x');

    expect(localStorage.getItem('os-x')).toBe('{"state":{}}');
    expect(localStorage.length).toBe(1);
  });

  it('lets the new key win and drops the legacy one', () => {
    localStorage.setItem('os-x', '{"state":{"v":"new"}}');
    localStorage.setItem('bc-x', '{"state":{"v":"old"}}');

    migrateLegacyStorageKey('bc-x', 'os-x');

    expect(localStorage.getItem('os-x')).toBe('{"state":{"v":"new"}}');
    expect(localStorage.getItem('bc-x')).toBeNull();
  });

  it('drops a malformed legacy value without writing the new key or throwing', () => {
    localStorage.setItem('bc-x', '{not json');

    expect(() => migrateLegacyStorageKey('bc-x', 'os-x')).not.toThrow();

    expect(localStorage.getItem('os-x')).toBeNull();
    expect(localStorage.getItem('bc-x')).toBeNull();
  });

  it('uses the adopt callback, and drops the value when it returns null', () => {
    localStorage.setItem('bc-x', '"keep"');
    migrateLegacyStorageKey('bc-x', 'os-x', (raw) => raw.toUpperCase());
    expect(localStorage.getItem('os-x')).toBe('"KEEP"');

    localStorage.setItem('bc-y', '"drop"');
    migrateLegacyStorageKey('bc-y', 'os-y', () => null);
    expect(localStorage.getItem('os-y')).toBeNull();
    expect(localStorage.getItem('bc-y')).toBeNull();
  });

  it('keeps the legacy key when storage refuses the write, without throwing', () => {
    localStorage.setItem('bc-x', '{"state":{}}');
    const spy = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('quota');
    });

    expect(() => migrateLegacyStorageKey('bc-x', 'os-x')).not.toThrow();
    spy.mockRestore();

    expect(localStorage.getItem('bc-x')).toBe('{"state":{}}');
    expect(localStorage.getItem('os-x')).toBeNull();
  });
});
