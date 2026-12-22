import type { HttpError } from '../../infrastructure/api/httpClient';

// 403 public_triggers_disabled: the instance refuses a trigger made public
// (create with visibility=public, or update of a private trigger to public).
export const isPublicTriggersDisabledError = (err: unknown): boolean =>
  err instanceof Error &&
  (err as HttpError).status === 403 &&
  (err as HttpError).data?.error === 'public_triggers_disabled';

// 409 slug_exists: trigger slugs are unique across the instance, private triggers included.
export const isSlugExistsError = (err: unknown): boolean =>
  err instanceof Error &&
  (err as HttpError).status === 409 &&
  (err as HttpError).data?.error === 'slug_exists';
