-- Remove rotation tracking columns
DROP INDEX IF EXISTS idx_refresh_tokens_rotated;
DROP INDEX IF EXISTS idx_refresh_tokens_revoked;
DROP INDEX IF EXISTS idx_refresh_tokens_family_gen;
DROP INDEX IF EXISTS idx_refresh_tokens_family_id;

ALTER TABLE refresh_tokens
DROP COLUMN IF EXISTS rotated_at,
DROP COLUMN IF EXISTS revoked_at,
DROP COLUMN IF EXISTS generation,
DROP COLUMN IF EXISTS family_id;
