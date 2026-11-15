export const SLUG_MIN_LENGTH = 3;
export const SLUG_MAX_LENGTH = 50;

const SLUG_PATTERN = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;

/** Lowercase, hyphenate and trim a free-form name into a candidate slug. */
export const slugify = (value: string): string =>
  value
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');

/** Backend rule: 3-50 characters, lowercase alphanumeric and single hyphens. */
export const isValidSlug = (value: string): boolean => {
  if (value.length < SLUG_MIN_LENGTH || value.length > SLUG_MAX_LENGTH) return false;
  return SLUG_PATTERN.test(value);
};
