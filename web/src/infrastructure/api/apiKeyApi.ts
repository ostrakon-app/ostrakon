import {
  APIKey,
  APIKeyCreatedResponse,
  CreateAPIKeyRequest,
} from '../../domain/entities/ApiKey';
import { httpClient } from './httpClient';

// API response types (snake_case from backend)
interface APIKeyResponse {
  id: string;
  name: string;
  scopes: string[];
  created_at: string;
  last_used_at?: string;
}

interface APIKeyCreatedAPIResponse {
  id: string;
  name: string;
  key: string;
  scopes: string[];
  created_at: string;
}

// Mappers
const mapApiKeyToDomain = (api: APIKeyResponse): APIKey => ({
  id: api.id,
  name: api.name,
  scopes: api.scopes,
  createdAt: api.created_at,
  lastUsedAt: api.last_used_at,
});

const mapApiKeyCreatedToDomain = (api: APIKeyCreatedAPIResponse): APIKeyCreatedResponse => ({
  id: api.id,
  name: api.name,
  key: api.key,
  scopes: api.scopes,
  createdAt: api.created_at,
});

export const apiKeyApi = {
  list: async (): Promise<APIKey[]> => {
    const response = await httpClient.get<APIKeyResponse[]>('/keys');
    return response.map(mapApiKeyToDomain);
  },

  create: async (data: CreateAPIKeyRequest): Promise<APIKeyCreatedResponse> => {
    const response = await httpClient.post<APIKeyCreatedAPIResponse>('/keys', data);
    return mapApiKeyCreatedToDomain(response);
  },

  delete: async (id: string): Promise<void> => {
    await httpClient.delete(`/keys/${id}`);
  },
};
