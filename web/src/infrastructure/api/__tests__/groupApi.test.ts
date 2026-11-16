import { describe, it, expect, vi, beforeEach } from 'vitest';
import { groupApi } from '../groupApi';
import { httpClient } from '../httpClient';

vi.mock('../httpClient', () => ({
  httpClient: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    patch: vi.fn(),
    delete: vi.fn(),
  },
}));

const mockGet = httpClient.get as ReturnType<typeof vi.fn>;
const mockPost = httpClient.post as ReturnType<typeof vi.fn>;

beforeEach(() => {
  vi.clearAllMocks();
});

describe('groupApi', () => {
  describe('list', () => {
    it('calls GET /groups without a filter', async () => {
      mockGet.mockResolvedValue([]);
      await groupApi.list();

      expect(mockGet).toHaveBeenCalledWith('/groups');
    });

    it('encodes the tenant owner filter', async () => {
      mockGet.mockResolvedValue([]);
      await groupApi.list('tenant:acme');

      expect(mockGet).toHaveBeenCalledWith('/groups?owner=tenant%3Aacme');
    });

    it('passes the personal owner filter unchanged', async () => {
      mockGet.mockResolvedValue([]);
      await groupApi.list('personal');

      expect(mockGet).toHaveBeenCalledWith('/groups?owner=personal');
    });
  });

  describe('create', () => {
    it('forwards the owner workspace in the request body', async () => {
      mockPost.mockResolvedValue({});
      await groupApi.create({
        name: 'Prod',
        color: '#00ff00',
        icon: 'folder',
        owner: 'tenant:acme',
      });

      expect(mockPost).toHaveBeenCalledWith('/groups', {
        name: 'Prod',
        color: '#00ff00',
        icon: 'folder',
        owner: 'tenant:acme',
      });
    });
  });

  describe('getGeo', () => {
    it('calls GET /groups/:id/geo and maps the response', async () => {
      mockGet.mockResolvedValue({ group_id: 'g1', countries: { US: 5 }, cities: [] });

      const result = await groupApi.getGeo('g1', { from: 'now-7d', to: 'now' });

      expect(mockGet).toHaveBeenCalledWith('/groups/g1/geo?from=now-7d&to=now');
      expect(result).toEqual({ countries: { US: 5 }, cities: [] });
    });
  });
});
