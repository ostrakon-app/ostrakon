-- 037_events_cursor_index.up.sql
-- BEC-202 step (c), part 2: index serving the (time, id) keyset cursor.
--
-- Must stay a SINGLE statement. CREATE INDEX CONCURRENTLY is refused on a
-- hypertable, and a multi-statement file would run in one implicit transaction,
-- which forbids timescaledb.transaction_per_chunk. With one statement the index
-- is built chunk by chunk, each chunk in its own transaction: ingest is only
-- blocked on the chunk being indexed, instead of the whole table for the whole
-- build. The redundant idx_events_trigger_id is dropped in 038.
-- Rollout order: see 035_events_id_column.up.sql.

CREATE INDEX idx_events_trigger_time_id ON events (trigger_id, time DESC, id DESC) WITH (timescaledb.transaction_per_chunk);
