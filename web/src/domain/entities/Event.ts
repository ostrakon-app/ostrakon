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
