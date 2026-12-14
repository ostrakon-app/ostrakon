import { httpClient } from './httpClient';

// What the confirm page shows about a pending CLI login.
export interface DeviceRequest {
  client: string;
  ip: string;
  userAgent: string;
  createdAt: string;
  expiresAt: string;
  // The address of this browser, to compare with `ip`.
  viewerIp: string;
}

interface APIDeviceLookup {
  client: string;
  ip: string;
  user_agent: string;
  created_at: string;
  expires_at: string;
  viewer_ip: string;
}

export const deviceApi = {
  lookup: async (userCode: string): Promise<DeviceRequest> => {
    const response = await httpClient.post<APIDeviceLookup>('/auth/device/lookup', { user_code: userCode });
    return {
      client: response.client,
      ip: response.ip,
      userAgent: response.user_agent,
      createdAt: response.created_at,
      expiresAt: response.expires_at,
      viewerIp: response.viewer_ip,
    };
  },

  approve: async (userCode: string): Promise<void> => {
    await httpClient.post('/auth/device/approve', { user_code: userCode });
  },

  deny: async (userCode: string): Promise<void> => {
    await httpClient.post('/auth/device/deny', { user_code: userCode });
  },
};
