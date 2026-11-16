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

import { useListTruncationStore } from '../../../presentation/stores/listTruncationStore';
import { httpClient } from '../httpClient';
import { triggerApi } from '../triggerApi';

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
  owner_type: 'account' as const,
  owner_id: 'acc-1',
  visibility: 'public' as const,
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
        ownerType: 'account',
        ownerId: 'acc-1',
        visibility: 'public',
        createdAt: '2024-01-01T00:00:00Z',
        allowPublicEvents: true,
        eventMode: 'both',
        maxBatchSize: 50,
        totalEvents: 42,
        groupId: null,
        publicQuota: undefined,
      });
    });

    it('maps owner_name and flags a capped owner=all list through X-Truncated', async () => {
      mockGet.mockImplementation((_url, _skipAuth, onHeaders: (h: Headers) => void) => {
        onHeaders(new Headers({ 'X-Truncated': 'true' }));
        return Promise.resolve([{ ...apiTrigger, owner_type: 'tenant', owner_id: 'org-1', owner_name: 'Acme' }]);
      });

      const result = await triggerApi.list(undefined, 'all');

      expect(mockGet).toHaveBeenCalledWith('/triggers?owner=all', false, expect.any(Function));
      expect(result[0].ownerName).toBe('Acme');
      expect(useListTruncationStore.getState().triggersTruncated).toBe(true);
    });

    it('clears the truncation flag when the owner=all list is complete', async () => {
      useListTruncationStore.getState().setTriggersTruncated(true);
      mockGet.mockImplementation((_url, _skipAuth, onHeaders: (h: Headers) => void) => {
        onHeaders(new Headers());
        return Promise.resolve([]);
      });

      await triggerApi.list(undefined, 'all');

      expect(useListTruncationStore.getState().triggersTruncated).toBe(false);
    });

    it('passes tags as query parameter', async () => {
      mockGet.mockResolvedValue([]);
      await triggerApi.list('public,test');

      expect(mockGet).toHaveBeenCalledWith('/triggers?tags=public%2Ctest');
    });

    it('passes owner as query parameter', async () => {
      mockGet.mockResolvedValue([]);
      await triggerApi.list(undefined, 'tenant:acme');

      expect(mockGet).toHaveBeenCalledWith('/triggers?owner=tenant%3Aacme');
    });

    it('passes tags and owner together', async () => {
      mockGet.mockResolvedValue([]);
      await triggerApi.list('public,test', 'personal');

      expect(mockGet).toHaveBeenCalledWith('/triggers?tags=public%2Ctest&owner=personal');
    });
  });

  describe('get', () => {
    it('calls GET /triggers/:id', async () => {
      mockGet.mockResolvedValue(apiTrigger);
      const result = await triggerApi.get('trig-1');

      expect(mockGet).toHaveBeenCalledWith('/triggers/trig-1');
      expect(result.id).toBe('trig-1');
    });

    it('maps owner_type, owner_id and visibility', async () => {
      mockGet.mockResolvedValue({
        ...apiTrigger,
        owner_type: 'tenant',
        owner_id: 'tenant-42',
        visibility: 'private',
      });
      const result = await triggerApi.get('trig-1');

      expect(result.ownerType).toBe('tenant');
      expect(result.ownerId).toBe('tenant-42');
      expect(result.visibility).toBe('private');
    });

    it('normalizes an unknown owner_type and empty owner_id', async () => {
      mockGet.mockResolvedValue({
        ...apiTrigger,
        owner_type: '',
        owner_id: '',
        visibility: '',
      });
      const result = await triggerApi.get('trig-1');

      expect(result.ownerType).toBe('account');
      expect(result.ownerId).toBe('acc-1');
      // The public tag has no meaning: a missing visibility reads as private.
      expect(result.visibility).toBe('private');
    });

    it('reads a legacy tenant visibility as private', async () => {
      mockGet.mockResolvedValue({
        ...apiTrigger,
        owner_type: 'tenant',
        tags: [],
        visibility: 'tenant',
      });
      const result = await triggerApi.get('trig-1');

      expect(result.visibility).toBe('private');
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
        description: undefined,
        tags: [],
        allow_public_events: undefined,
        public_quota: undefined,
        event_mode: undefined,
        max_batch_size: undefined,
        group_id: null,
        owner: undefined,
      });
      expect(result.id).toBe('trig-1');
    });

    it('forwards the owner workspace in the request body', async () => {
      mockPost.mockResolvedValue(apiTrigger);
      await triggerApi.create({
        name: 'New',
        color: '#00FF00',
        owner: 'tenant:acme',
      });

      expect(mockPost).toHaveBeenCalledWith(
        '/triggers',
        expect.objectContaining({ owner: 'tenant:acme' }),
      );
    });
  });

  describe('visibility', () => {
    it('forwards visibility on create and update', async () => {
      mockPost.mockResolvedValue(apiTrigger);
      mockPatch.mockResolvedValue(apiTrigger);

      await triggerApi.create({ name: 'New', color: '#00FF00', visibility: 'public' });
      await triggerApi.update('trig-1', { visibility: 'private', allow_public_events: false });

      expect(mockPost).toHaveBeenCalledWith(
        '/triggers',
        expect.objectContaining({ visibility: 'public' }),
      );
      expect(mockPatch).toHaveBeenCalledWith(
        '/triggers/trig-1',
        expect.objectContaining({ visibility: 'private', allow_public_events: false }),
      );
    });

    it('ignores the public tag when reading visibility', async () => {
      mockGet.mockResolvedValue({ ...apiTrigger, tags: ['public'], visibility: 'private' });

      expect((await triggerApi.get('trig-1')).visibility).toBe('private');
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

      expect(mockPatch).toHaveBeenCalledWith(
        '/triggers/trig-1',
        expect.objectContaining({ group_id: 'group-1' }),
      );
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
