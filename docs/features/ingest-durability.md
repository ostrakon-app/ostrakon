# Ingest durability

## Guarantee

A `202` on `POST /triggers/{id}/events` (or `/events/batch`) means the event is **accepted in memory**. It is **not persisted** yet.

- Events go into an in-memory buffer (`buffer.size`), then workers insert them in batches (`buffer.batch_size`, `buffer.flush_interval`).
- Graceful shutdown (SIGTERM) drains the buffer and flushes everything, within the shutdown timeout.
- A crash or `kill -9` loses what is still in memory. There is no write-ahead log, and the client is not told.
- Once a 202 is sent, nothing tells the client about a later loss. The metrics below are the only signal.

## Loss window

Defaults (`config.go`): `size: 10000`, `batch_size: 500`, `flush_interval: 1s`, `workers: 4`.

On a crash, the loss is bounded by about `flush_interval` of traffic plus the batches being inserted (at most `workers` x `batch_size` = 2000 events by default), plus whatever is queued behind them. At a steady rate the queue is near empty, so expect the last second or so. Under a burst or a slow database the queue can hold up to `buffer.size` events, and all of them are at risk.

## Full buffer

When the buffer is full, `Push` does not block: the event is not accepted and is counted. The client is told: a single event gets `503 buffer_full`; a batch gets `202` with `accepted` lower than the number sent (the rest is dropped), or `503` if none fit. A client that retries on 503 loses nothing here. After shutdown has started, `Push` refuses new events too: single ingest gets `503 shutting_down` (batch: same `503` when none fit, or a short `accepted`). It is the same retry-later signal as `buffer_full`, with a distinct code so a client or a load balancer can tell a deploy from overload. A warning is logged at most once every 10 s, with `suppressed` (the number of drops since the previous warning) and the buffer `capacity`.

## Failed inserts

A batch insert is retried 3 times (100, 200, 400 ms backoff). If it still fails, the whole batch is dropped and counted. A panic during the insert is recovered the same way: the batch is counted in `flush_failed`, logged with its stack, and the worker keeps running.

## Metrics

| Metric | Type | Meaning |
|--------|------|---------|
| `becounted_events_dropped_total` | counter | Events refused because the buffer was full (client got a 503 or a short `accepted`). |
| `becounted_events_flush_failed_total` | counter | Events (not batches) in batches whose insert failed after all retries. |
| `becounted_events_lost_shutdown_total` | counter | Events still queued or in an insert when the shutdown timeout fired. |

Companions: `becounted_events_ingested_total` (accepted), `becounted_events_flushed_total` (persisted), `becounted_event_buffer_size` / `becounted_event_buffer_capacity` (fill level).

Reading them:

- Any increase of `flush_failed` or `lost_shutdown` is silent data loss (the client got a 202). `dropped` is loss the client was told about (503 or short `accepted`). Alert on `increase(...[5m]) > 0` for these two.
- `dropped` rising with `buffer_size` near `buffer_capacity`: ingest outpaces the database. Raise `buffer.size` / `workers`, or fix the database.
- `flush_failed` rising: the database is failing or refusing the batches. Check API logs (`flush failed after all retries`).
- `lost_shutdown` rising: shutdown was cut short, usually a slow database during a deploy. A crash cannot be counted (the process is gone): estimate it from the window above.
- Rough accounting: `ingested - flushed - flush_failed - lost_shutdown` is what is still in memory (it also includes events lost in a crash).

## Change note (BEC-246)

`becounted_events_dropped_total` also counted failed-insert events before. It now only counts buffer-full drops, as its help text says. Failed inserts moved to `becounted_events_flush_failed_total`. A dashboard summing on `dropped` alone should add the new counters.

## Not done

No durability rework (WAL, queue, ack after insert). Measure first: decide from these counters whether it is worth it.
