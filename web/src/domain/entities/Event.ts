export interface EventMetadata {
  _source_ip?: string;
  _user_agent?: string;
  _timestamp?: string;
  [key: string]: unknown;
}

export interface TriggerEvent {
  time: string;
  triggerId: string;
  metadata: EventMetadata;
}

export interface TriggerEventsResponse {
  triggerId: string;
  events: TriggerEvent[];
  nextCursor: string | null;
  hasMore: boolean;
}

export interface TriggerEventsParams {
  from?: string;
  to?: string;
  filter?: string;
  sort?: 'asc' | 'desc';
  limit?: number;
  cursor?: string;
}

/** One page of `GET /events`: the events of a scope, in one global descending order. */
export interface ScopedEventsResponse {
  events: TriggerEvent[];
  /** Opaque: sent back verbatim as the next `cursor`. */
  nextCursor: string | null;
  hasMore: boolean;
  /** Requested `trigger_ids` that do not exist or that the caller may not read. */
  skippedTriggerIds: string[];
  /** The scope holds more triggers than the server cap: only the oldest are read. */
  truncated: boolean;
}

// jsonb_typeof values the API can return: object, array and null included.
export type MetadataFieldType = 'string' | 'number' | 'boolean' | 'object' | 'array' | 'null';

/**
 * Per-key figures served next to the schema (BEC-359): `present` events carry the
 * key, among `distinct` values (`distinctCapped` when the count stopped at the cap).
 * Optional until the API ships them.
 */
/** Coverage and cardinality of one key over the sampled events of `GET /events/schema` (field_stats). */
export interface MetadataFieldStats {
  present?: number;
  distinct?: number;
  distinctCapped?: boolean;
}

export interface MetadataSchemaResponse {
  triggerId: string;
  fields: Record<string, MetadataFieldType>;
  stats?: Record<string, MetadataFieldStats>;
  totalEventsAnalyzed: number;
}

export type MetadataFilters = Record<string, string | number | boolean>;

export interface MetadataFacetValue {
  value: string | number | boolean;
  count: number;
}

/** Facets of one metadata field over all the events of a range, computed server-side. */
export interface MetadataFacets {
  triggerId: string;
  field: string;
  totalEvents: number;
  present: number;
  top: MetadataFacetValue[];
  /** Only set when at least one event holds a number under the field. */
  min: number | null;
  max: number | null;
}

export interface MetadataFacetsParams {
  field: string;
  from?: string;
  to?: string;
  filter?: string;
  limit?: number;
}

/** `GET /events/schema`: the metadata schema merged over a scope. */
export interface ScopedMetadataSchema {
  fields: Record<string, MetadataFieldType>;
  stats?: Record<string, MetadataFieldStats>;
  totalEventsAnalyzed: number;
  skippedTriggerIds: string[];
  truncated: boolean;
}

/** `GET /events/facets`: the facets of one field merged over a scope. */
export interface ScopedMetadataFacets {
  field: string;
  totalEvents: number;
  present: number;
  top: MetadataFacetValue[];
  min: number | null;
  max: number | null;
  skippedTriggerIds: string[];
  truncated: boolean;
}

/** One value of the dimension of a breakdown, and how many events carry it. */
export interface BreakdownBucket {
  key: string;
  count: number;
  /** Sum of the measured key; present with `measure=sum:<key>` only (`count` is then the events summed). */
  value?: number;
}

/** One (dimension, cross) pair; a `null` `crossKey` gathers the cross values beyond the limit. */
export interface BreakdownPair {
  key: string;
  crossKey: string | null;
  count: number;
  /** Sum of the measured key; present with `measure=sum:<key>` only. */
  value?: number;
}

/**
 * `GET /events/breakdown`: exact event counts per value of one axis (or per pair
 * of axes) over a scope. `hour` keys are 0-23, `weekday` keys 1 (Monday) to 7.
 */
export interface ScopedBreakdown {
  dimension: string;
  cross: string | null;
  /** `count`, or `sum:<key>` when the breakdown sums a numeric metadata key. */
  measure?: string;
  /** Events carrying the dimension; `total` minus the buckets' sum is what the limit cut. */
  total: number;
  /** Sum behind `total`; present with `measure=sum:<key>` only. */
  totalValue?: number;
  buckets: BreakdownBucket[];
  pairs: BreakdownPair[];
  skippedTriggerIds: string[];
  truncated: boolean;
}

export interface BreakdownParams {
  /** `hour`, `weekday`, `@country` or a metadata key. */
  dimension: string;
  cross?: string;
  /** IANA zone `hour` and `weekday` are read in (server default UTC). */
  tz?: string;
  /** `count` (server default) or `sum:<metadata key>`. */
  measure?: string;
  from?: string;
  to?: string;
  filter?: string;
  limit?: number;
}
