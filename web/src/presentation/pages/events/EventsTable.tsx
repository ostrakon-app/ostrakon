import { ChevronDown, ChevronRight } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { TriggerEvent } from '@/domain/entities/Event';
import { Button, ErrorState, Skeleton } from '@/presentation/components/ui';
import { MAX_TABLE_FIELDS } from './eventsExplorerModel';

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
const COLUMN_COUNT = MAX_TABLE_FIELDS + 2;
// The time column must fit the widest locale time ("12:00:00 AM") plus the
// expand chevron without overflowing into the trigger column's color dot.
const GRID_COLUMNS = 'grid grid-cols-[96px_150px_repeat(4,minmax(0,1fr))] items-center gap-3';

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
  // The design keeps four field columns even when fewer fields are known, so
  // the grid template never shifts between loads.
  const columns = Array.from({ length: MAX_TABLE_FIELDS }, (_, index) => fields[index] ?? '');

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
    <div className="border-border bg-surface flex min-w-0 flex-1 flex-col overflow-hidden rounded-lg border">
      <div className="overflow-x-auto">
        <div className="min-w-[640px]" role="table" aria-label={t('title')}>
          <div role="rowgroup">
            <div
              role="row"
              className={`${GRID_COLUMNS} text-text-secondary px-3.5 py-2.5 font-mono text-xs font-medium`}
            >
              <div role="columnheader">{t('table.time')}</div>
              <div role="columnheader">{t('table.trigger')}</div>
              {columns.map((field, index) => (
                <div
                  key={field || `empty-${index}`}
                  role="columnheader"
                  className={field ? 'text-primary-text truncate' : undefined}
                  title={field || undefined}
                >
                  {field}
                </div>
              ))}
            </div>
          </div>

          <div role="rowgroup">
            {isLoading ? (
              Array.from({ length: SKELETON_ROWS }, (_, index) => (
                <div
                  key={`skeleton-${index}`}
                  role="row"
                  className={`${GRID_COLUMNS} border-border border-t px-3.5 py-1.5`}
                >
                  {Array.from({ length: COLUMN_COUNT }, (__, cell) => (
                    <div key={cell} role="cell">
                      <Skeleton className="h-4 w-full" />
                    </div>
                  ))}
                </div>
              ))
            ) : error ? (
              <div role="row">
                <div role="cell" aria-colspan={COLUMN_COUNT} className="border-border border-t p-4">
                  <ErrorState
                    title={t('table.error')}
                    description={t('table.errorDescription')}
                    onRetry={onRetry}
                    retryLabel={t('table.retry')}
                  />
                </div>
              </div>
            ) : events.length === 0 ? (
              <div role="row">
                <div
                  role="cell"
                  aria-colspan={COLUMN_COUNT}
                  className="border-border text-text-secondary border-t py-8 text-center"
                >
                  {t('table.empty')}
                </div>
              </div>
            ) : (
              events.map((event, index) => {
                const rowKey = `${event.triggerId}-${event.time}-${index}`;
                const expanded = expandedRow === rowKey;
                const panelId = `event-json-${index}`;
                return (
                  <React.Fragment key={rowKey}>
                    <div
                      role="row"
                      tabIndex={0}
                      onClick={() => toggleRow(rowKey)}
                      onKeyDown={(keyEvent) => {
                        if (keyEvent.target !== keyEvent.currentTarget) return;
                        if (keyEvent.key === 'Enter' || keyEvent.key === ' ') {
                          keyEvent.preventDefault();
                          toggleRow(rowKey);
                        }
                      }}
                      className={`${GRID_COLUMNS} hover:bg-surface-hover focus-visible:ring-primary cursor-pointer px-3.5 py-1.5 font-mono text-xs transition-colors outline-none focus-visible:ring-2`}
                    >
                      <div role="cell">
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
                          className="focus-visible:ring-primary text-text-secondary flex items-center gap-1.5 rounded outline-none focus-visible:ring-2"
                        >
                          {expanded ? (
                            <ChevronDown className="size-3 shrink-0" />
                          ) : (
                            <ChevronRight className="size-3 shrink-0" />
                          )}
                          <span className="whitespace-nowrap tabular-nums">
                            {formatTime(event.time)}
                          </span>
                        </button>
                      </div>
                      <div role="cell" className="flex min-w-0 items-center gap-2">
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
                      </div>
                      {columns.map((field, columnIndex) => (
                        <div
                          key={field || `empty-${columnIndex}`}
                          role="cell"
                          className="text-text-secondary truncate"
                          title={field ? formatValue(event.metadata?.[field]) : undefined}
                        >
                          {field ? formatValue(event.metadata?.[field]) : '—'}
                        </div>
                      ))}
                    </div>
                    {expanded && (
                      <div role="row">
                        <div role="cell" aria-colspan={COLUMN_COUNT}>
                          <pre
                            id={panelId}
                            className="border-border bg-background text-text-secondary m-0 overflow-x-auto border-t py-3 pr-4 pl-24 font-mono text-xs leading-relaxed"
                          >
                            {buildJson(event)}
                          </pre>
                        </div>
                      </div>
                    )}
                  </React.Fragment>
                );
              })
            )}
          </div>
        </div>
      </div>

      <div className="border-border flex flex-wrap items-center gap-3 border-t px-4 py-2.5">
        <span className="text-text-secondary text-xs" aria-live="polite">
          {t('table.loaded', { count: events.length })}
        </span>
        <span
          className="text-text-secondary min-w-0 flex-1 truncate font-mono text-xs"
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
          <span className="text-text-secondary text-xs">{t('table.end')}</span>
        ) : null}
      </div>
    </div>
  );
};
