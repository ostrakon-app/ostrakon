export interface Group {
  id: string;
  name: string;
  color: string;
  icon: string;
  ownerType: string;
  ownerId: string;
  // Organization name, only set on the owner=all list (tenant-owned groups).
  ownerName?: string;
  triggerCount: number;
  totalEvents: number;
  createdAt: string;
  updatedAt: string;
}

export interface CreateGroupRequest {
  name: string;
  color: string;
  icon: string;
  owner?: string;
}

export interface UpdateGroupRequest {
  name?: string;
  color?: string;
  icon?: string;
}

export interface GroupStatsResponse {
  groupId: string;
  from: string;
  to: string;
  total: number;
  buckets: { time: string; count: number }[];
}
