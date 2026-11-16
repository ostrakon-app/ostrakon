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

/** A field's facets over the triggers in scope. */
export interface MergedFieldFacets {
  totalEvents: number;
  present: number;
  top: FacetValue[];
  min: number | null;
  max: number | null;
}

/** Share of events carrying a field, as a whole percent. */
export function facetCoveragePercent(present: number, totalEvents: number): number {
  return totalEvents === 0 ? 0 : Math.round((present / totalEvents) * 100);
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
