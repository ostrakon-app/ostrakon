-- 039_events_hourly_aggregate.up.sql
-- BEC-231: hourly pre-aggregate of events for GET /events/breakdown.
--
-- One row per (hour, trigger) with the number of events. The hour and weekday axes of the
-- breakdown read it instead of scanning raw events; every other axis (metadata keys, and
-- _geo_country: adding it to the key makes the view as big as the raw table on sparse
-- triggers), and any request with a metadata filter, stays on raw events.
-- See docs/features/events-hourly-aggregate.md.
--
-- WITH NO DATA: nothing is materialised here (CREATE ... WITH DATA cannot run in this
-- transaction anyway). The refresh policy below fills it in the background. Real-time
-- (materialized_only = false): the part not yet materialised is aggregated from raw events
-- at query time, so figures are exact before, during and after the backfill.
-- Rollout order with 035-038: independent, the view does not read events.id.

CREATE MATERIALIZED VIEW events_hourly
WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT
    time_bucket(INTERVAL '1 hour', time) AS bucket,
    trigger_id,
    count(*) AS n
FROM events
GROUP BY 1, 2
WITH NO DATA;

-- 7-day chunks (default would be 70) so the retention below drops old data promptly.
SELECT set_chunk_time_interval('events_hourly', INTERVAL '7 days');

-- Breakdown windows are capped at 30 days (maxFacetLookback). The last hour is left to
-- the real-time part: no event is stamped more than seconds late, so a materialised hour
-- is never invalidated by ingest. A delete or backdated write inside the window is
-- re-materialised by the next run (and right away by RefreshBreakdownAggregate).
SELECT add_continuous_aggregate_policy('events_hourly',
    start_offset      => INTERVAL '31 days',
    end_offset        => INTERVAL '1 hour',
    schedule_interval => INTERVAL '15 minutes');

-- Nothing older than the lookback is ever read: do not keep aggregates of purged events
-- past it either.
SELECT add_retention_policy('events_hourly', INTERVAL '45 days');
