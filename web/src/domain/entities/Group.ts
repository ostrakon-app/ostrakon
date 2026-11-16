export interface Group {
  id: string;
  name: string;
  color: string;
  icon: string;
  ownerType: string;
  ownerId: string;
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
