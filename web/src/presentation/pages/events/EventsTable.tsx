import { ChevronDown, ChevronRight } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { TriggerEvent } from '@/domain/entities/Event';
import { EmptyState } from '@/presentation/components/features/EmptyState';
import { Button, ErrorState, Skeleton } from '@/presentation/components/ui';

interface EventsTableProps {
  events: TriggerEvent[];
  fields: string[];
  triggerNames: Record<string, string>;
  triggerColors: Record<string, string>;
  nextCursor: string | null;
  isLoading: boolean;
  isFetchingNextPage: boolean;
  isPlaceholderData: boolean;
  hasMore: boolean;
  error: Error | null;
  onLoadMore: () => void;
  onRetry: () => void;
}

const SKELETON_ROWS = 6;

function formatValue(value: unknown): string {
  if (value === undefined || value === null) return '—';
  if (typeof value === 'object') return JSON.stringify(value);
  return String(value);
}

export const EventsTable: React.FC<EventsTableProps> = ({
  events,
  fields,
  triggerNames,
  triggerColors,
  nextCursor,
  isLoading,
  isFetchingNextPage,
  isPlaceholderData,
  hasMore,
  error,
  onLoadMore,
  onRetry,
}) => {
  const { t, i18n } = useTranslation('events');
  const [expandedRow, setExpandedRow] = useState<string | null>(null);
  const columnCount = fields.length + 2;

  const formatTime = (iso: string) => {
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) return iso;
    return new Intl.DateTimeFormat(i18n.language, {
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    }).format(date);
  };

  const buildJson = (event: TriggerEvent) =>
    JSON.stringify(
      {
        time: event.time,
        trigger_id: event.triggerId,
        trigger_name: triggerNames[event.triggerId] ?? null,
        metadata: event.metadata,
      },
      null,
      2,
    );

  const toggleRow = (key: string) => {
    setExpandedRow((previous) => (previous === key ? null : key));
  };

  return (
    <div className="border-border bg-surface flex min-w-0 flex-1 flex-col overflow-hidden rounded-xl border">
      <div className="overflow-x-auto">
        <table className="w-full min-w-[720px] border-collapse text-sm">
          <thead>
            <tr className="border-border border-b text-left">
              <th className="text-text-muted px-3 py-2 text-xs font-medium tracking-widest uppercase">
                {t('table.time')}
              </th>
              <th className="text-text-muted px-3 py-2 text-xs font-medium tracking-widest uppercase">
                {t('table.trigger')}
              </th>
              {fields.map((field) => (
                <th
                  key={field}
                  className="text-primary max-w-[220px] truncate px-3 py-2 font-mono text-xs font-medium"
                  title={field}
                >
                  {field}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {isLoading ? (
              Array.from({ length: SKELETON_ROWS }, (_, index) => (
                <tr key={`skeleton-${index}`} className="border-border border-b last:border-b-0">
                  {Array.from({ length: columnCount }, (__, cell) => (
                    <td key={cell} className="px-3 py-2.5">
                      <Skeleton className="h-4 w-full" />
                    </td>
                  ))}
                </tr>
              ))
            ) : error ? (
              <tr>
                <td colSpan={columnCount} className="p-4">
                  <ErrorState
                    title={t('table.error')}
                    description={t('table.errorDescription')}
                    onRetry={onRetry}
                    retryLabel={t('table.retry')}
                  />
                </td>
              </tr>
            ) : events.length === 0 ? (
              <tr>
                <td colSpan={columnCount}>
                  <EmptyState title={t('table.empty')} description={t('table.emptyDescription')} />
                </td>
              </tr>
            ) : (
              events.map((event, index) => {
                const rowKey = `${event.triggerId}-${event.time}-${index}`;
                const expanded = expandedRow === rowKey;
                const panelId = `event-json-${index}`;
                return (
                  <React.Fragment key={rowKey}>
                    <tr
                      onClick={() => toggleRow(rowKey)}
                      className="border-border hover:bg-surface-hover cursor-pointer border-b transition-colors"
                    >
                      <td className="text-text-muted px-3 py-2 font-mono text-xs whitespace-nowrap tabular-nums">
                        <button
                          type="button"
                          onClick={(clickEvent) => {
                            clickEvent.stopPropagation();
                            toggleRow(rowKey);
                          }}
                          aria-expanded={expanded}
                          aria-controls={expanded ? panelId : undefined}
                          aria-label={t(expanded ? 'table.collapse' : 'table.expand', {
                            time: formatTime(event.time),
                          })}
                          className="focus-visible:ring-primary flex items-center gap-1.5 rounded outline-none focus-visible:ring-2"
                        >
                          {expanded ? (
                            <ChevronDown className="size-3 shrink-0" />
                          ) : (
                            <ChevronRight className="size-3 shrink-0" />
                          )}
                          {formatTime(event.time)}
                        </button>
                      </td>
                      <td className="px-3 py-2">
                        <span className="flex min-w-0 items-center gap-2">
                          <span
                            aria-hidden="true"
                            className="size-1.5 shrink-0 rounded-sm"
                            style={{
                              backgroundColor:
                                triggerColors[event.triggerId] || 'var(--color-primary)',
                            }}
                          />
                          <span className="text-text-primary truncate">
                            {triggerNames[event.triggerId] ?? event.triggerId}
                          </span>
                        </span>
                      </td>
                      {fields.map((field) => (
                        <td
                          key={field}
                          className="text-text-secondary max-w-[220px] truncate px-3 py-2 font-mono text-xs"
                          title={formatValue(event.metadata?.[field])}
                        >
                          {formatValue(event.metadata?.[field])}
                        </td>
                      ))}
                    </tr>
                    {expanded && (
                      <tr id={panelId} className="border-border border-b">
                        <td colSpan={columnCount} className="bg-background p-0">
                          <pre className="text-text-secondary m-0 overflow-x-auto px-4 py-3 font-mono text-xs leading-relaxed">
                            {buildJson(event)}
                          </pre>
                        </td>
                      </tr>
                    )}
                  </React.Fragment>
                );
              })
            )}
          </tbody>
        </table>
      </div>

      <div className="border-border flex flex-wrap items-center gap-3 border-t px-4 py-2.5">
        <span className="text-text-secondary text-xs" aria-live="polite">
          {t('table.loaded', { count: events.length })}
        </span>
        <span
          className="text-text-muted min-w-0 flex-1 truncate font-mono text-xs"
          title={nextCursor ?? undefined}
        >
          {nextCursor ? t('table.nextCursor', { cursor: nextCursor }) : ''}
        </span>
        {hasMore || isPlaceholderData ? (
          <Button
            variant="secondary"
            className="px-3 py-1.5 text-xs"
            onClick={onLoadMore}
            isLoading={isFetchingNextPage || isPlaceholderData}
            disabled={isPlaceholderData}
            icon={<ChevronDown className="size-4" />}
          >
            {isPlaceholderData ? t('table.refreshing') : t('table.loadMore')}
          </Button>
        ) : events.length > 0 ? (
          <span className="text-text-muted text-xs">{t('table.end')}</span>
        ) : null}
      </div>
    </div>
  );
};
