import { describe, it, expect, vi, beforeEach } from 'vitest';

vi.mock('../httpClient', () => ({
  httpClient: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    patch: vi.fn(),
    delete: vi.fn(),
  },
}));

import { apiKeyApi } from '../apiKeyApi';
import { httpClient } from '../httpClient';

const mockGet = httpClient.get as ReturnType<typeof vi.fn>;
const mockPost = httpClient.post as ReturnType<typeof vi.fn>;
const mockDelete = httpClient.delete as ReturnType<typeof vi.fn>;

beforeEach(() => {
  vi.clearAllMocks();
});

describe('apiKeyApi', () => {
  describe('list', () => {
    it('calls GET /keys and maps response', async () => {
      mockGet.mockResolvedValue([
        {
          id: 'key-1',
          name: 'My Key',
          scopes: ['trigger:read:*'],
          created_at: '2024-01-01T00:00:00Z',
          last_used_at: '2024-01-02T00:00:00Z',
        },
      ]);

      const result = await apiKeyApi.list();

      expect(mockGet).toHaveBeenCalledWith('/keys');
      expect(result[0]).toEqual({
        id: 'key-1',
        name: 'My Key',
        scopes: ['trigger:read:*'],
        createdAt: '2024-01-01T00:00:00Z',
        lastUsedAt: '2024-01-02T00:00:00Z',
      });
    });

    it('handles empty list', async () => {
      mockGet.mockResolvedValue([]);
      const result = await apiKeyApi.list();
      expect(result).toEqual([]);
    });
  });

  describe('create', () => {
    it('calls POST /keys and returns key with secret', async () => {
      mockPost.mockResolvedValue({
        id: 'key-1',
        name: 'New Key',
        key: 'sk_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx',
        scopes: ['trigger:read:*', 'trigger:hit:*'],
        created_at: '2024-01-01T00:00:00Z',
      });

      const result = await apiKeyApi.create({
        name: 'New Key',
        scopes: ['trigger:read:*', 'trigger:hit:*'],
      });

      expect(mockPost).toHaveBeenCalledWith('/keys', {
        name: 'New Key',
        scopes: ['trigger:read:*', 'trigger:hit:*'],
      });
      expect(result.key).toBe('sk_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx');
    });
  });

  describe('delete', () => {
    it('calls DELETE /keys/:id', async () => {
      mockDelete.mockResolvedValue(undefined);
      await apiKeyApi.delete('key-1');

      expect(mockDelete).toHaveBeenCalledWith('/keys/key-1');
    });
  });
});
