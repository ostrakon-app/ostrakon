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

import { triggerApi } from '../triggerApi';
import { httpClient } from '../httpClient';

const mockGet = httpClient.get as ReturnType<typeof vi.fn>;
const mockPost = httpClient.post as ReturnType<typeof vi.fn>;
const mockPatch = httpClient.patch as ReturnType<typeof vi.fn>;
const mockDelete = httpClient.delete as ReturnType<typeof vi.fn>;

const apiTrigger = {
  id: 'trig-1',
  name: 'My Trigger',
  slug: 'my-trigger',
  color: '#FF0000',
  description: 'desc',
  tags: ['public'],
  account_id: 'acc-1',
  created_at: '2024-01-01T00:00:00Z',
  allow_public_events: true,
  event_mode: 'both' as const,
  max_batch_size: 50,
  total_events: 42,
  group_id: null,
};

beforeEach(() => {
  vi.clearAllMocks();
});

describe('triggerApi', () => {
  describe('list', () => {
    it('calls GET /triggers and maps response', async () => {
      mockGet.mockResolvedValue([apiTrigger]);
      const result = await triggerApi.list();

      expect(mockGet).toHaveBeenCalledWith('/triggers');
      expect(result[0]).toEqual({
        id: 'trig-1',
        name: 'My Trigger',
        slug: 'my-trigger',
        color: '#FF0000',
        description: 'desc',
        tags: ['public'],
        accountId: 'acc-1',
        createdAt: '2024-01-01T00:00:00Z',
        allowPublicEvents: true,
        eventMode: 'both',
        maxBatchSize: 50,
        totalEvents: 42,
        groupId: null,
        publicQuota: undefined,
      });
    });

    it('passes tags as query parameter', async () => {
      mockGet.mockResolvedValue([]);
      await triggerApi.list('public,test');

      expect(mockGet).toHaveBeenCalledWith('/triggers?tags=public%2Ctest');
    });
  });

  describe('get', () => {
    it('calls GET /triggers/:id', async () => {
      mockGet.mockResolvedValue(apiTrigger);
      const result = await triggerApi.get('trig-1');

      expect(mockGet).toHaveBeenCalledWith('/triggers/trig-1');
      expect(result.id).toBe('trig-1');
    });
  });

  describe('create', () => {
    it('calls POST /triggers with mapped request body', async () => {
      mockPost.mockResolvedValue(apiTrigger);
      const result = await triggerApi.create({
        name: 'New',
        color: '#00FF00',
        tags: [],
      });

      expect(mockPost).toHaveBeenCalledWith('/triggers', {
        name: 'New',
        color: '#00FF00',
        tags: [],
      });
      expect(result.id).toBe('trig-1');
    });
  });

  describe('update', () => {
    it('calls PATCH /triggers/:id with mapped body', async () => {
      mockPatch.mockResolvedValue(apiTrigger);
      await triggerApi.update('trig-1', { name: 'Updated' });

      expect(mockPatch).toHaveBeenCalledWith('/triggers/trig-1', { name: 'Updated' });
    });

    it('includes group_id in update body', async () => {
      mockPatch.mockResolvedValue(apiTrigger);
      await triggerApi.update('trig-1', { group_id: 'group-1' });

      expect(mockPatch).toHaveBeenCalledWith('/triggers/trig-1', expect.objectContaining({ group_id: 'group-1' }));
    });
  });

  describe('delete', () => {
    it('calls DELETE /triggers/:id', async () => {
      mockDelete.mockResolvedValue(undefined);
      await triggerApi.delete('trig-1');

      expect(mockDelete).toHaveBeenCalledWith('/triggers/trig-1');
    });
  });
});
