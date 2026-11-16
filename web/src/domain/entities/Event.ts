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

export interface MetadataSchemaResponse {
  triggerId: string;
  fields: Record<string, MetadataFieldType>;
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
