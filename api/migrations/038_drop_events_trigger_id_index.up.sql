-- 038_drop_events_trigger_id_index.up.sql
-- BEC-202 step (c), part 3: idx_events_trigger_id (trigger_id, time DESC) is a
-- strict prefix of idx_events_trigger_time_id (037), so it only costs ingest.

DROP INDEX IF EXISTS idx_events_trigger_id;
