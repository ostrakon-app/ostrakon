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
  expires_in_hours?: number; // 1-168 (1h to 7 days)
}

export interface InvitationListResponse {
  invitations: Invitation[];
}
