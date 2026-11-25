import React from 'react';
import { useTranslation } from 'react-i18next';
import { MetadataFilters, MetadataSchemaResponse, TriggerEvent } from '@/domain/entities/Event';
import { EmptyState } from '@/presentation/components/features/EmptyState';
import { EventsLog } from '@/presentation/components/features/EventsLog';
import { MetadataFilterSelector } from '@/presentation/components/ui/MetadataFilterSelector';

interface TriggerEventsTabProps {
  events: TriggerEvent[];
  isLoading: boolean;
  isFetchingNextPage: boolean;
  hasNextPage: boolean;
  onLoadMore: () => void;
  filters: MetadataFilters;
  onFiltersChange: (filters: MetadataFilters) => void;
  metadataSchema?: MetadataSchemaResponse;
  isLoadingSchema: boolean;
}

export const TriggerEventsTab: React.FC<TriggerEventsTabProps> = ({
  events,
  isLoading,
  isFetchingNextPage,
  hasNextPage,
  onLoadMore,
  filters,
  onFiltersChange,
  metadataSchema,
  isLoadingSchema,
}) => {
  const { t } = useTranslation('triggers');
  const isEmpty = !isLoading && events.length === 0;

  const handleRemoveFilter = (field: string) => {
    const next = { ...filters };
    delete next[field];
    onFiltersChange(next);
  };

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-sm font-semibold text-text-primary">{t('events.title')}</h2>
          <p className="text-xs text-text-secondary">{t('events.subtitle')}</p>
        </div>
        {metadataSchema?.fields && (
          <MetadataFilterSelector
            fields={metadataSchema.fields}
            filters={filters}
            onChange={onFiltersChange}
            isLoading={isLoadingSchema}
          />
        )}
      </div>

      <div className="min-h-[320px] rounded-lg border border-border bg-surface p-4">
        {isEmpty ? (
          <EmptyState
            title={t('events.emptyTitle')}
            description={t('events.emptyDescription')}
          />
        ) : (
          <EventsLog
            events={events}
            isLoading={isLoading}
            isFetchingNextPage={isFetchingNextPage}
            hasNextPage={hasNextPage}
            onLoadMore={onLoadMore}
            isEmpty={isEmpty}
            filters={filters}
            onRemoveFilter={handleRemoveFilter}
          />
        )}
      </div>
    </div>
  );
};
