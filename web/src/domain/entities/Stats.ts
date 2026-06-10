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
