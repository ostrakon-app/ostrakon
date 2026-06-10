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

export type MetadataFieldType = 'string' | 'number' | 'boolean';

export interface MetadataSchemaResponse {
  triggerId: string;
  fields: Record<string, MetadataFieldType>;
  totalEventsAnalyzed: number;
}

export type MetadataFilters = Record<string, string | number | boolean>;
