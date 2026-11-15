-- 028_backfill_session_family_id.down.sql
-- No-op: the backfill cannot be reversed. A session's previous NULL family is
-- indistinguishable from a family assigned by the API, and clearing family_id
-- would re-open the revocation gap this migration closes. The column itself
-- stays (026 owns it).

SELECT 1;
