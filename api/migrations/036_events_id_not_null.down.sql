-- 036_events_id_not_null.down.sql
ALTER TABLE events ALTER COLUMN id DROP NOT NULL;
