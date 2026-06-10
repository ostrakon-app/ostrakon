// APIKey entity - aligned with OpenAPI spec

export interface APIKey {
  id: string;
  name: string;
  scopes: string[];
  createdAt: string;
  lastUsedAt?: string;
}

export interface APIKeyCreatedResponse {
  id: string;
  name: string;
  key: string; // Full key, only shown once at creation
  scopes: string[];
  createdAt: string;
}

export interface CreateAPIKeyRequest {
  name: string;
  scopes: string[];
}

