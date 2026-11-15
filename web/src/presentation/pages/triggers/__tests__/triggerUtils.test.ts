import { isValidSlug, slugify } from '../triggerUtils';

describe('slugify', () => {
  it('lowercases and hyphenates a free-form name', () => {
    expect(slugify('My Trigger!')).toBe('my-trigger');
  });

  it('collapses separators and trims hyphens', () => {
    expect(slugify('  --Hello   World-- ')).toBe('hello-world');
  });

  it('returns an empty string when nothing usable remains', () => {
    expect(slugify('!!!')).toBe('');
  });
});

describe('isValidSlug', () => {
  it('accepts lowercase alphanumeric words separated by single hyphens', () => {
    expect(isValidSlug('user-signups-2')).toBe(true);
  });

  it('rejects uppercase characters', () => {
    expect(isValidSlug('User-Signups')).toBe(false);
  });

  it('rejects leading, trailing and consecutive hyphens', () => {
    expect(isValidSlug('-user')).toBe(false);
    expect(isValidSlug('user-')).toBe(false);
    expect(isValidSlug('user--signups')).toBe(false);
  });

  it('rejects values shorter than 3 or longer than 50 characters', () => {
    expect(isValidSlug('ab')).toBe(false);
    expect(isValidSlug('a'.repeat(51))).toBe(false);
    expect(isValidSlug('a'.repeat(50))).toBe(true);
  });
});
