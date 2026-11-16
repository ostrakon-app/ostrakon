// Stats entities - aligned with OpenAPI spec

export interface BucketResponse {
  time: string;
  count: number;
}

export interface StatsResponse {
  triggerId: string;
  total: number;
  from: string;
  to: string;
  buckets: BucketResponse[];
}

/**
 * Buckets of several triggers from one scoped call. A readable trigger without
 * events has an entry with no buckets; a skipped one has no entry at all, so
 * "no entry" (unknown) never reads as "0 events".
 */
export interface ScopedStats {
  triggers: Record<string, BucketResponse[]>;
  skippedTriggerIds: string[];
  truncated: boolean;
}

// Legacy - kept for backward compatibility during migration
export interface StatsPoint {
  bucket: string;
  count: number;
  total_value: number;
}

export interface GlobalStats {
  periodEvents: number;
  totalEvents: number;
  mostActive: string;
}
