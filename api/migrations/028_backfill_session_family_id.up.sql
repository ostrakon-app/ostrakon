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
-- token_hash is indexed but not unique, so the join is made deterministic:
-- DISTINCT ON keeps the highest generation per (hash, account) — the current
-- token of that chain — and the account_id match keeps a hash collision from
-- crossing accounts.
--
-- Data-only migration, so it is kept apart from the schema change in 026. Both
-- statements only touch NULL rows, so re-running is a no-op. sessions holds one
-- row per login, so no CONCURRENTLY is needed.

UPDATE sessions s
SET family_id = current_token.family_id
FROM (
    SELECT DISTINCT ON (token_hash, account_id) token_hash, account_id, family_id
    FROM refresh_tokens
    ORDER BY token_hash, account_id, generation DESC
) current_token
WHERE s.family_id IS NULL
  AND current_token.token_hash = s.refresh_token_hash
  AND current_token.account_id = s.account_id;

UPDATE sessions
SET family_id = gen_random_uuid()
WHERE family_id IS NULL;
