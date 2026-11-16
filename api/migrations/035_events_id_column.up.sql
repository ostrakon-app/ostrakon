-- 035_events_id_column.up.sql
-- BEC-202 step (a): add events.id, the tie-breaker of the (time, id) keyset
-- cursor of the events pagination. Several events can share one timestamp.
--
-- ROLLOUT ORDER (never collapse these steps into one deployment):
--   (a) 035  this file          nullable column + sequence default, no rewrite
--   (b)      becounted migrate backfill-event-ids   (data step, per-day transactions)
--   (c) 036  NOT NULL, 037 index (trigger_id, time DESC, id DESC), 038 drop old index
--   (d)      deploy the binary that READS id (it refuses to start before (c))
-- Run (a) with `becounted migrate up --to 35`. A plain `migrate up` on a
-- populated events table is refused before it starts (it would otherwise chain
-- into 036 and leave the database dirty). See docs/features/events-id-cursor.md.
--
-- Not bigserial / GENERATED AS IDENTITY: identity columns are refused on a
-- hypertable, and bigserial rewrites every chunk under ACCESS EXCLUSIVE. A
-- nullable bigint is a catalog-only change; the sequence DEFAULT is applied to
-- new rows only, so BulkInsert (CopyFrom omits id) keeps working untouched.
-- Existing rows stay NULL until step (b). No UNIQUE / primary key: a hypertable
-- unique index must contain the time column and (time, id) buys nothing here.

ALTER TABLE events ADD COLUMN id bigint;

CREATE SEQUENCE events_id_seq AS bigint OWNED BY events.id;

ALTER TABLE events ALTER COLUMN id SET DEFAULT nextval('events_id_seq');
