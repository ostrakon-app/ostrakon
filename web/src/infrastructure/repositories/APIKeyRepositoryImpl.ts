import {
  APIKey,
  APIKeyCreatedResponse,
  CreateAPIKeyRequest,
} from '../../domain/entities/ApiKey';
import { APIKeyRepository } from '../../domain/repositories/APIKeyRepository';
import { apiKeyApi } from '../api/apiKeyApi';

export class APIKeyRepositoryImpl implements APIKeyRepository {
  async getAll(): Promise<APIKey[]> {
    return apiKeyApi.list();
  }

  async create(data: CreateAPIKeyRequest): Promise<APIKeyCreatedResponse> {
    return apiKeyApi.create(data);
  }

  async delete(id: string): Promise<void> {
    await apiKeyApi.delete(id);
  }
}

export const apiKeyRepository = new APIKeyRepositoryImpl();
