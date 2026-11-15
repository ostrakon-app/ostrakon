/** Time window and bucket size a chart axis is built from. */
export interface ChartWindow {
  fromMs: number;
  toMs: number;
  intervalMs: number;
}

// TimescaleDB anchors every bucket grid on 2000-01-03, not the Unix epoch:
// 7d buckets start on Mondays and 30d buckets are offset from epoch multiples.
export const BUCKET_ORIGIN_MS = Date.UTC(2000, 0, 3);

/**
 * Bucket boundaries for a chart axis.
 *
 * Every stats bucket lands on the same backend grid, so the axis is stepped
 * from the earliest bucket and extended back to the requested window. That
 * keeps 7d/30d buckets aligned with the backend origin. A window without any
 * bucket falls back to the same origin so an empty chart does not jump when
 * the first event lands.
 */
export function buildSlots(window: ChartWindow, bucketTimes: number[]): number[] {
  const { fromMs, toMs, intervalMs } = window;
  if (intervalMs <= 0 || toMs < fromMs) return [];

  let start: number;
  if (bucketTimes.length > 0) {
    start = bucketTimes[0];
    for (const time of bucketTimes) {
      if (time < start) start = time;
    }
    // `>=` keeps the bucket that contains `fromMs`; otherwise the axis width
    // would depend on whether that first bucket happens to hold events.
    while (start - intervalMs >= fromMs) start -= intervalMs;
  } else {
    start =
      BUCKET_ORIGIN_MS + Math.ceil((fromMs - BUCKET_ORIGIN_MS) / intervalMs) * intervalMs;
  }

  const slots: number[] = [];
  for (let slot = start; slot <= toMs; slot += intervalMs) slots.push(slot);
  return slots;
}
