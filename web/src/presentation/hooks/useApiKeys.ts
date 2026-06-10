import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { CreateAPIKeyRequest } from '../../domain/entities/ApiKey';
import { apiKeyRepository } from '../../infrastructure/repositories';
import { events, track } from '../../lib/umami';
import {
  getApiKeysUseCase,
  createApiKeyUseCase,
  deleteApiKeyUseCase,
} from '../../shared/useCases/apiKeys';

export const API_KEYS_QUERY_KEY = ['apiKeys'];

export function useApiKeys() {
  const getApiKeys = getApiKeysUseCase(apiKeyRepository);

  return useQuery({
    queryKey: API_KEYS_QUERY_KEY,
    queryFn: () => getApiKeys(),
  });
}

export function useCreateApiKey() {
  const queryClient = useQueryClient();
  const createApiKey = createApiKeyUseCase(apiKeyRepository);

  return useMutation({
    mutationFn: (data: CreateAPIKeyRequest) => createApiKey(data),
    onSuccess: (_, data) => {
      track(events.apiKeyCreate, { scopes: data.scopes.join(',') });
      queryClient.invalidateQueries({ queryKey: API_KEYS_QUERY_KEY });
    },
  });
}

export function useDeleteApiKey() {
  const queryClient = useQueryClient();
  const deleteApiKey = deleteApiKeyUseCase(apiKeyRepository);

  return useMutation({
    mutationFn: (id: string) => deleteApiKey(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: API_KEYS_QUERY_KEY });
    },
  });
}
