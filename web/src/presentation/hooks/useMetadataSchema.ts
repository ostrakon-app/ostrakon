import { useQuery } from '@tanstack/react-query';
import { eventRepository } from '../../infrastructure/repositories';
import { getMetadataSchemaUseCase } from '../../shared/useCases/events';

export const METADATA_SCHEMA_QUERY_KEY = ['metadataSchema'];

export function useMetadataSchema(triggerId: string | undefined) {
  const getMetadataSchema = getMetadataSchemaUseCase(eventRepository);

  return useQuery({
    queryKey: [...METADATA_SCHEMA_QUERY_KEY, triggerId],
    queryFn: () => {
      if (!triggerId) throw new Error('triggerId is required');
      return getMetadataSchema(triggerId);
    },
    enabled: !!triggerId,
    staleTime: 5 * 60 * 1000, // 5 minutes - schema doesn't change often
  });
}
