-- 038_drop_events_trigger_id_index.down.sql
-- Single statement for the same reason as 037: built chunk by chunk.

CREATE INDEX idx_events_trigger_id ON events (trigger_id, time DESC) WITH (timescaledb.transaction_per_chunk);
