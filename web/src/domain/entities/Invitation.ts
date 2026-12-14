// Invitation entity - for sharing triggers via invitation links

export interface Invitation {
  id: string;
  token: string;
  triggerId: string;
  permissions: string[];
  createdAt: string;
  expiresAt: string;
  used: boolean;
  usedAt?: string;
  usedBy?: string;
}

export interface CreateInvitationRequest {
  permissions: string[];
  expires_in_hours?: number; // 1-720 (1h to 30 days)
}

export interface InvitationListResponse {
  invitations: Invitation[];
}
