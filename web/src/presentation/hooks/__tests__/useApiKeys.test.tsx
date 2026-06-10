import { renderHook, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import React from 'react';
import { useApiKeys, useCreateApiKey, useDeleteApiKey, API_KEYS_QUERY_KEY } from '../useApiKeys';
import { apiKeyRepository } from '@/infrastructure/repositories';
import { APIKey, APIKeyCreatedResponse } from '@/domain/entities/ApiKey';

vi.mock('@/infrastructure/repositories', () => ({
  apiKeyRepository: {
    getAll: vi.fn(),
    create: vi.fn(),
    delete: vi.fn(),
  },
  triggerRepository: {},
  eventRepository: {},
  authRepository: {},
  publicTriggerRepository: {},
}));

const createWrapper = () => {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
};

const mockApiKeys: APIKey[] = [
  {
    id: 'key-1',
    name: 'Test Key',
    scopes: ['trigger:read:*'],
    createdAt: '2024-01-01T00:00:00Z',
  },
  {
    id: 'key-2',
    name: 'Another Key',
    scopes: ['trigger:read:*', 'trigger:write:*'],
    createdAt: '2024-01-02T00:00:00Z',
    lastUsedAt: '2024-01-10T00:00:00Z',
  },
];

describe('useApiKeys', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('fetches and returns API keys', async () => {
    vi.mocked(apiKeyRepository.getAll).mockResolvedValue(mockApiKeys);

    const { result } = renderHook(() => useApiKeys(), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data).toEqual(mockApiKeys);
    expect(result.current.data).toHaveLength(2);
  });

  it('handles error state', async () => {
    vi.mocked(apiKeyRepository.getAll).mockRejectedValue(new Error('Network error'));

    const { result } = renderHook(() => useApiKeys(), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(result.current.error).toBeDefined();
  });

  it('starts in loading state', () => {
    vi.mocked(apiKeyRepository.getAll).mockReturnValue(new Promise(() => {}));

    const { result } = renderHook(() => useApiKeys(), {
      wrapper: createWrapper(),
    });

    expect(result.current.isLoading).toBe(true);
  });
});

describe('useCreateApiKey', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('creates an API key successfully', async () => {
    const createdKey: APIKeyCreatedResponse = {
      id: 'key-3',
      name: 'New Key',
      key: 'bc_test_key_123',
      scopes: ['trigger:read:*'],
      createdAt: '2024-01-15T00:00:00Z',
    };
    vi.mocked(apiKeyRepository.create).mockResolvedValue(createdKey);

    const { result } = renderHook(() => useCreateApiKey(), {
      wrapper: createWrapper(),
    });

    result.current.mutate({ name: 'New Key', scopes: ['trigger:read:*'] });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data).toEqual(createdKey);
  });
});

describe('useDeleteApiKey', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('deletes an API key successfully', async () => {
    vi.mocked(apiKeyRepository.delete).mockResolvedValue(undefined);

    const { result } = renderHook(() => useDeleteApiKey(), {
      wrapper: createWrapper(),
    });

    result.current.mutate('key-1');

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(apiKeyRepository.delete).toHaveBeenCalledWith('key-1');
  });
});
