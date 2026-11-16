-- 036_events_id_not_null.up.sql
-- BEC-202 step (c), part 1: events.id becomes NOT NULL.
--
-- Run ONLY after `becounted migrate backfill-event-ids` (step b). It fails
-- loudly while any row still has a NULL id, leaving the schema untouched (the
-- file runs in one implicit transaction). Never ship it in the same deployment
-- as the binary that reads id: that binary additionally refuses to start until
-- 037 is applied. See 035_events_id_column.up.sql for the full order.
--
-- CHECK ... NOT VALID takes a brief lock, VALIDATE scans under a lock that
-- does not block writes, and with a validated CHECK on id IS NOT NULL
-- PostgreSQL 12+ skips the full-table scan of SET NOT NULL.

DO $$
DECLARE
    missing bigint;
BEGIN
    SELECT count(*) INTO missing FROM events WHERE id IS NULL;
    IF missing > 0 THEN
        RAISE EXCEPTION 'events.id backfill incomplete: % row(s) still have a NULL id; run `becounted migrate backfill-event-ids` then retry', missing;
    END IF;
END
$$;

ALTER TABLE events ADD CONSTRAINT events_id_not_null CHECK (id IS NOT NULL) NOT VALID;
ALTER TABLE events VALIDATE CONSTRAINT events_id_not_null;
ALTER TABLE events ALTER COLUMN id SET NOT NULL;
ALTER TABLE events DROP CONSTRAINT events_id_not_null;
