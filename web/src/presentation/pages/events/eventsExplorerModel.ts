import { MetadataFacets, MetadataFieldType, TriggerEvent } from '@/domain/entities/Event';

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

/** A field's facets summed over the triggers in scope. */
export interface MergedFieldFacets {
  totalEvents: number;
  present: number;
  top: FacetValue[];
  min: number | null;
  max: number | null;
}

/**
 * Sums the per-trigger facets of one field into the explorer scope.
 *
 * The API is trigger-scoped, so totals, presence and counts are summed
 * client-side; min/max are exact. The merged top-N is an approximation: each
 * trigger only returns its own top values, so a value that ranks below the
 * cut-off in one trigger is undercounted there. Callers over-fetch per trigger
 * to keep the error small.
 */
export function mergeMetadataFacets(
  results: Array<MetadataFacets | undefined>,
  limit = 5,
): MergedFieldFacets {
  let totalEvents = 0;
  let present = 0;
  let min: number | null = null;
  let max: number | null = null;
  const counts = new Map<string, { value: string | number | boolean; count: number }>();

  for (const result of results) {
    if (!result) continue;
    totalEvents += result.totalEvents;
    present += result.present;
    if (result.min !== null) min = min === null ? result.min : Math.min(min, result.min);
    if (result.max !== null) max = max === null ? result.max : Math.max(max, result.max);
    for (const { value, count } of result.top) {
      // JSON.stringify keeps 1, "1" and true apart.
      const key = JSON.stringify(value);
      const existing = counts.get(key);
      if (existing) {
        existing.count += count;
      } else {
        counts.set(key, { value, count });
      }
    }
  }

  const top = [...counts.values()]
    .sort((left, right) => right.count - left.count)
    .slice(0, limit)
    .map(({ value, count }) => ({ value, label: String(value), count }));

  return { totalEvents, present, top, min, max };
}

/** Share of events carrying a field, as a whole percent. */
export function facetCoveragePercent(present: number, totalEvents: number): number {
  return totalEvents === 0 ? 0 : Math.round((present / totalEvents) * 100);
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
