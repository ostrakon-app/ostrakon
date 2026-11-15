import { MetadataFieldType, TriggerEvent } from '@/domain/entities/Event';

/** Field columns the events table shows; shared with `computeTableFields`. */
export const MAX_TABLE_FIELDS = 4;

export interface MergedMetadataSchema {
  fields: Record<string, MetadataFieldType>;
  totalEventsAnalyzed: number;
}

export interface FacetValue {
  value: unknown;
  label: string;
  count: number;
}

/**
 * Merges the per-trigger metadata schemas into a single global schema.
 *
 * The backend only exposes the schema per trigger, so the explorer unions the
 * fields and sums the analyzed event counts. The first type seen for a key wins
 * to keep the sidebar stable while queries resolve.
 */
export function mergeMetadataSchemas(
  schemas: Array<
    { fields: Record<string, MetadataFieldType>; totalEventsAnalyzed: number } | undefined
  >,
): MergedMetadataSchema {
  const fields: Record<string, MetadataFieldType> = {};
  let totalEventsAnalyzed = 0;

  for (const schema of schemas) {
    if (!schema) continue;
    totalEventsAnalyzed += schema.totalEventsAnalyzed;
    for (const [key, type] of Object.entries(schema.fields)) {
      if (!Object.hasOwn(fields, key)) fields[key] = type;
    }
  }

  return { fields, totalEventsAnalyzed };
}

/**
 * Share of the loaded events that carry a metadata field, as a whole percent.
 *
 * The denominator is the rows currently in the browser, not the server-side
 * analyzed count, so the sidebar labels the value "of loaded". Metadata is
 * attacker-controlled, hence `Object.hasOwn`: `field in metadata` would count
 * inherited keys such as `constructor` as present in every event.
 */
export function computeFieldCoverage(events: TriggerEvent[], field: string): number {
  if (events.length === 0) return 0;
  let present = 0;
  for (const event of events) {
    if (event.metadata && Object.hasOwn(event.metadata, field)) present += 1;
  }
  return Math.round((present / events.length) * 100);
}

/** Counts the values of a metadata field across the loaded events. */
export function computeFieldFacets(events: TriggerEvent[], field: string, limit = 5): FacetValue[] {
  const counts = new Map<string, { value: unknown; count: number }>();

  for (const event of events) {
    if (!event.metadata || !Object.hasOwn(event.metadata, field)) continue;
    const value = event.metadata[field];
    // Facets are clickable filters, so only keep values the API can match
    // exactly (`metadata @> {key: value}`) with a primitive JSON value.
    if (value === null || value === undefined || typeof value === 'object') continue;
    const key = String(value);
    const existing = counts.get(key);
    if (existing) {
      existing.count += 1;
    } else {
      counts.set(key, { value, count: 1 });
    }
  }

  return [...counts.values()]
    .sort((left, right) => right.count - left.count)
    .slice(0, limit)
    .map((entry) => ({
      value: entry.value,
      label: entry.value == null ? 'null' : String(entry.value),
      count: entry.count,
    }));
}

/** Returns the min/max of a numeric metadata field, ignoring other types. */
export function computeNumericRange(
  events: TriggerEvent[],
  field: string,
): { min: number; max: number } | null {
  let min = Number.POSITIVE_INFINITY;
  let max = Number.NEGATIVE_INFINITY;
  let found = false;

  for (const event of events) {
    const value = event.metadata?.[field];
    if (typeof value !== 'number' || Number.isNaN(value)) continue;
    found = true;
    min = Math.min(min, value);
    max = Math.max(max, value);
  }

  return found ? { min, max } : null;
}

/** Sorts events newest first without mutating the input array. */
export function sortEventsByTimeDesc(events: TriggerEvent[]): TriggerEvent[] {
  return [...events].sort(
    (left, right) => new Date(right.time).getTime() - new Date(left.time).getTime(),
  );
}

/** Sorted union of every metadata key present in the loaded events. */
export function collectEventFields(events: TriggerEvent[]): string[] {
  const keys = new Set<string>();
  for (const event of events) {
    for (const key of Object.keys(event.metadata ?? {})) keys.add(key);
  }
  return [...keys].sort((left, right) => left.localeCompare(right));
}

/**
 * Picks the columns shown in the events table. The schema is authoritative
 * while it loads; loaded events are the fallback so the table never renders
 * empty columns.
 */
export function computeTableFields(
  schemaFields: string[],
  events: TriggerEvent[],
  max = MAX_TABLE_FIELDS,
): string[] {
  const fields = schemaFields.length > 0 ? schemaFields : collectEventFields(events);
  return fields.slice(0, max);
}

// Metadata is attacker-controlled (public ingestion), so neutralise spreadsheet
// formula injection before the CSV is opened in Excel/Sheets.
const FORMULA_INJECTION_PREFIX = /^[=+\-@\t\r]/;

function csvCell(value: string): string {
  const safe = FORMULA_INJECTION_PREFIX.test(value) ? `'${value}` : value;
  return `"${safe.replace(/"/g, '""')}"`;
}

function serializeCell(value: unknown): string {
  if (value == null) return '';
  if (typeof value === 'object') return JSON.stringify(value);
  return String(value);
}

/**
 * Builds a CSV from the rows already loaded in the browser.
 *
 * TODO(BEC-93): replace with the server-side CSV export endpoint once it lands.
 */
export function buildEventsCsv(
  events: TriggerEvent[],
  triggerNames: Record<string, string>,
): string {
  const fields = collectEventFields(events);
  const header = ['time', 'trigger_id', 'trigger_name', ...fields];
  const lines = [header.map(csvCell).join(',')];

  for (const event of events) {
    const row = [
      event.time,
      event.triggerId,
      triggerNames[event.triggerId] ?? '',
      ...fields.map((field) => serializeCell(event.metadata?.[field])),
    ];
    lines.push(row.map(csvCell).join(','));
  }

  return lines.join('\n');
}
