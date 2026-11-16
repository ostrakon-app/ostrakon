-- 035_events_id_column.down.sql
ALTER TABLE events ALTER COLUMN id DROP DEFAULT;
DROP SEQUENCE IF EXISTS events_id_seq;
ALTER TABLE events DROP COLUMN IF EXISTS id;
