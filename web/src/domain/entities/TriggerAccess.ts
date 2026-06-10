// TriggerAccess entity - for direct access grants to triggers

export interface TriggerAccess {
  id: string;
  triggerId: string;
  accountId: string;
  permissions: string[];
  grantedAt: string;
  grantedBy: string;
}

export interface GrantAccessRequest {
  account_id: string;
  permissions: string[];
}

export interface AccessListResponse {
  access: TriggerAccess[];
}
