import { Activity } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { TriggerEvent } from '../../../domain/entities/Event';
import { EmptyState } from './EmptyState';
import { EventRow } from './EventRow';

interface LiveFeedProps {
  events: TriggerEvent[];
  maxVisible?: number;
  loading?: boolean;
}

export const LiveFeed: React.FC<LiveFeedProps> = ({
  events,
  maxVisible = 50,
  loading = false,
}) => {
  const { t } = useTranslation('common');
  const visible = events.slice(0, maxVisible);

  return (
    <div className="bg-surface border border-border rounded-lg overflow-hidden flex flex-col">
      <div className="flex items-center justify-between px-4 py-3 border-b border-border bg-surface-hover">
        <div className="flex items-center gap-2">
          <span className="w-2 h-2 rounded-full bg-primary animate-pulse" />
          <span className="font-semibold text-text-primary text-sm">{t('liveFeed.title')}</span>
        </div>
        {!loading && events.length > 0 && (
          <span className="text-xs font-medium px-2 py-0.5 rounded-full bg-surface text-text-secondary border border-border tabular-nums">
            {events.length > maxVisible ? t('liveFeed.eventsPlus', { count: maxVisible }) : t('liveFeed.eventCount', { count: events.length })}
          </span>
        )}
      </div>
      <div className="flex-1 overflow-y-auto px-4">
        {loading ? (
          <div className="py-3 space-y-3">
            {Array.from({ length: 5 }).map((_, i) => (
              <div key={i} className="flex items-center gap-4 py-1 animate-pulse">
                <span className="h-5 w-12 rounded-full bg-surface-hover" />
                <span className="h-4 flex-1 rounded bg-surface-hover" />
                <span className="h-4 w-20 rounded bg-surface-hover" />
              </div>
            ))}
          </div>
        ) : visible.length === 0 ? (
          <EmptyState
            title={t('liveFeed.noEventsYet')}
            description={t('liveFeed.noEventsDescription')}
            icon={<Activity className="w-8 h-8" />}
          />
        ) : (
          <div>
            {visible.map((event, index) => (
              <EventRow
                key={`${event.time}-${event.triggerId ?? index}`}
                event={event}
                isNew={index === 0}
              />
            ))}
          </div>
        )}
      </div>
    </div>
  );
};
