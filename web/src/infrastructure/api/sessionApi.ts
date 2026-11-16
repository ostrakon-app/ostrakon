import { LoginEvent, LoginHistoryPage, Session } from '../../domain/entities/Session';
import { httpClient } from './httpClient';

// API response types (snake_case from backend)
interface SessionResponse {
  id: string;
  device: string;
  ip: string;
  current: boolean;
  created_at: string;
  last_seen_at: string;
  expires_at: string;
}

interface LoginEventResponse {
  id: string;
  event_type: string;
  success: boolean;
  ip: string;
  device: string;
  created_at: string;
}

interface LoginHistoryResponse {
  events: LoginEventResponse[];
  next_cursor?: string;
  has_more: boolean;
}

// Mappers
const mapSessionToDomain = (api: SessionResponse): Session => ({
  id: api.id,
  device: api.device,
  ip: api.ip,
  current: api.current,
  createdAt: api.created_at,
  lastSeenAt: api.last_seen_at,
  expiresAt: api.expires_at,
});

const mapLoginEventToDomain = (api: LoginEventResponse): LoginEvent => ({
  id: api.id,
  eventType: api.event_type,
  success: api.success,
  ip: api.ip,
  device: api.device,
  createdAt: api.created_at,
});

export const sessionApi = {
  list: async (): Promise<Session[]> => {
    const response = await httpClient.get<SessionResponse[]>('/auth/sessions');
    return response.map(mapSessionToDomain);
  },

  revoke: async (id: string): Promise<void> => {
    await httpClient.delete(`/auth/sessions/${encodeURIComponent(id)}`);
  },

  loginHistory: async (cursor?: string): Promise<LoginHistoryPage> => {
    const query = cursor ? `?cursor=${encodeURIComponent(cursor)}` : '';
    const response = await httpClient.get<LoginHistoryResponse>(`/auth/login-history${query}`);
    return {
      events: response.events.map(mapLoginEventToDomain),
      nextCursor: response.next_cursor,
      hasMore: response.has_more,
    };
  },
};
