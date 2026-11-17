-- 039_events_hourly_aggregate.down.sql
-- Policies are removed with the view.

DROP MATERIALIZED VIEW IF EXISTS events_hourly;
