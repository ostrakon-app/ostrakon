// Trigger entity (replaces Action) - aligned with OpenAPI spec

export type EventMode = 'click' | 'batch' | 'both';

// Owner and visibility are returned by the API since BEC-97. They stay optional
// here so hand-built fixtures predating them keep type-checking; the mapper
// always populates them.
export type TriggerOwnerType = 'account' | 'tenant' | 'system';
export type TriggerVisibility = 'private' | 'public';

export interface PublicQuotaResponse {
  hourly_limit?: number;
  daily_limit?: number;
  current_hourly?: number;
  current_daily?: number;
}

export interface Trigger {
  id: string;
  name: string;
  slug: string | null;
  color: string | null;
  description?: string;
  tags: string[];
  // Absent, like ownerId, when the caller reads the trigger only because it is public.
  accountId?: string;
  ownerType?: TriggerOwnerType;
  ownerId?: string;
  // Organization name, only set on the owner=all list (tenant-owned triggers).
  ownerName?: string;
  visibility?: TriggerVisibility;
  createdAt: string;
  /** Server updated_at, sent back as `version` on update (optimistic locking). Opaque: never reformat it. */
  updatedAt?: string;
  allowPublicEvents: boolean;
  eventMode: EventMode;
  maxBatchSize: number | null;
  totalEvents: number;
  groupId: string | null;
  publicQuota?: PublicQuotaResponse;
}

export interface TriggerWithStats extends Trigger {
  count: number;
  trend: number[];
  buckets: { time: string; count: number }[];
  totalTriggers: string;
  colorClass: string;
  bgClass: string;
  strokeColor: string;
  icon: string;
  /** The stats call returned nothing for this trigger (skipped or past the cap): unknown, not 0 events. */
  statsUnavailable?: boolean;
  /** The grouped stats request failed: every trigger of the list is unavailable, the list itself is intact. */
  statsFailed?: boolean;
}

export interface CreateTriggerRequest {
  name: string;
  color: string;
  description?: string;
  tags?: string[];
  visibility?: TriggerVisibility;
  allow_public_events?: boolean;
  public_quota?: PublicQuotaRequest;
  event_mode?: EventMode;
  max_batch_size?: number | null;
  group_id?: string;
  owner?: string;
}

export interface PublicQuotaRequest {
  hourly_limit?: number;
  daily_limit?: number;
}

export interface UpdateTriggerRequest {
  name?: string;
  slug?: string | null;
  color?: string;
  description?: string;
  tags?: string[];
  visibility?: TriggerVisibility;
  allow_public_events?: boolean;
  public_quota?: PublicQuotaRequest;
  event_mode?: EventMode;
  max_batch_size?: number | null;
  group_id?: string | null;
  /** updated_at last read for this trigger; a stale one is refused with 409 stale_update. */
  version?: string;
}

export interface CreateEventRequest {
  metadata?: Record<string, unknown>;
}

// Public Trigger types (for /public/triggers endpoints)
export interface PublicTrigger {
  id: string;
  name: string;
  color: string | null;
  description?: string;
  tags: string[];
  /** Display label resolved by the API: tenant name, "Ostrakon" or a short account id. */
  owner: string;
  ownerType: TriggerOwnerType;
  allowPublicEvents: boolean;
  eventMode: EventMode;
  maxBatchSize: number | null;
  totalEvents: number;
}

export interface PublicTriggerListResponse {
  triggers: PublicTrigger[];
  total: number;
  limit: number;
  offset: number;
}

export interface PublicTriggerListParams {
  limit?: number;
  offset?: number;
  tags?: string;
  allowPublicEvents?: boolean;
  search?: string;
}

export interface PublicTriggerWithStats extends PublicTrigger {
  count: number;
  trend: number[];
  buckets: { time: string; count: number }[];
  colorClass: string;
  bgClass: string;
  strokeColor: string;
  /** The stats call returned nothing for this trigger (skipped): unknown, not 0 events. */
  statsUnavailable?: boolean;
}
