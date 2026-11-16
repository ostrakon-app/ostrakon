// Session and login history entities - aligned with OpenAPI spec

export interface Session {
  id: string;
  device: string; // Raw user agent reported by the client
  ip: string;
  current: boolean;
  createdAt: string;
  lastSeenAt: string;
  expiresAt: string;
}

export interface LoginEvent {
  id: string;
  eventType: string;
  success: boolean;
  ip: string;
  device: string; // Raw user agent reported by the client
  createdAt: string;
}

export interface LoginHistoryPage {
  events: LoginEvent[];
  nextCursor?: string;
  hasMore: boolean;
}
