-- Sessions carry the refresh token family of their login. The family is stable
-- across rotations, so a compromised or revoked session can be found and
-- revoked even when the presented token hash has already moved on.
-- Nullable: sessions created before this migration have no family recorded.
-- No CONCURRENTLY: sessions is small and the column is new, so the index build
-- takes no meaningful lock.

ALTER TABLE sessions ADD COLUMN IF NOT EXISTS family_id UUID;

CREATE INDEX IF NOT EXISTS idx_sessions_family_id ON sessions (family_id);
