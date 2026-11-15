-- 028_backfill_session_family_id.up.sql
-- Backfill sessions.family_id for rows created before 026_session_family_id.
--
-- Those rows have family_id NULL, so RevokeByFamilyID cannot reach them: a
-- token-reuse revocation leaves the session live until it expires (168h).
--
-- The family is recoverable. A session's refresh_token_hash is the hash of its
-- current refresh token, and refresh_tokens.family_id is stable across
-- rotations (015), so copying it over gives the session the same family the
-- auth service uses on the next refresh. Sessions whose token row is already
-- gone (expired and cleaned up, or deleted by a revoke) get a fresh family of
-- their own: they stay revocable by id, and a family matching no token is
-- harmless.
--
-- Data-only migration, so it is kept apart from the schema change in 026. Both
-- statements only touch NULL rows, so re-running is a no-op. sessions holds one
-- row per login, so no CONCURRENTLY is needed.

UPDATE sessions s
SET family_id = rt.family_id
FROM refresh_tokens rt
WHERE s.family_id IS NULL
  AND rt.token_hash = s.refresh_token_hash;

UPDATE sessions
SET family_id = gen_random_uuid()
WHERE family_id IS NULL;
