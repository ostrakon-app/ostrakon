import {
  APIKey,
  APIKeyCreatedResponse,
  CreateAPIKeyRequest,
} from '../entities/ApiKey';

export interface APIKeyRepository {
  getAll(): Promise<APIKey[]>;
  create(data: CreateAPIKeyRequest): Promise<APIKeyCreatedResponse>;
  delete(id: string): Promise<void>;
}
