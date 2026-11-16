import { Pencil, X } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import type { Pane, PaneScopeType } from '@/domain/entities/Pane';
import { EmptyState } from '@/presentation/components/features/EmptyState';
import { PaneChart } from '@/presentation/components/features/PaneChart';
import { Badge, Skeleton } from '@/presentation/components/ui';
import { usePaneEvents, usePanes, usePinnedPanes, usePinPane } from '@/presentation/hooks/usePanes';
import { dimensionLabelKey } from '@/presentation/pages/triggers/exploreData';

const PinnedPaneCard: React.FC<{ pane: Pane; showScopeBadge: boolean }> = ({
  pane,
  showScopeBadge,
}) => {
  const { t } = useTranslation(['dashboard', 'triggers']);
  const navigate = useNavigate();
  const { events, isLoading, isSampled } = usePaneEvents(pane);

  const pinPane = usePinPane();

  const labelKey = dimensionLabelKey(pane.config.dimension);
  const dimensionLabel = labelKey ? t(`triggers:${labelKey}`) : pane.config.dimension;
  const isMap = pane.config.viz === 'map';

  const openScope = () => navigate(`/trigger/${pane.scopeId}?tab=explore`);
  const editPane = () => navigate(`/${pane.scopeType}/${pane.scopeId}?tab=explore&pane=${pane.id}`);
  const unpin = () => pinPane.mutate({ id: pane.id, pinned: false });

  return (
    <section
      className={`flex min-w-0 flex-col gap-3 rounded-lg border border-border bg-surface p-4${
        isMap ? ' col-span-full' : ''
      }`}
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <h3 className="truncate text-sm font-semibold text-text-primary">{pane.name}</h3>
          <p className="font-mono text-xs text-text-muted">
            {isMap
              ? t('triggers:explore.map.subtitle')
              : t('pinned.subtitle', {
                  dimension: dimensionLabel,
                  range: pane.config.range,
                })}
          </p>
        </div>
        <div className="flex items-center gap-2">
          {isSampled && <Badge variant="warning">{t('pinned.sampled')}</Badge>}
          {showScopeBadge && (
            <Badge variant="neutral">
              {pane.scopeType === 'trigger' ? t('pinned.scopeTrigger') : t('pinned.scopeGroup')}
            </Badge>
          )}
          {pane.scopeType === 'trigger' && (
            <button
              type="button"
              onClick={openScope}
              className="rounded text-xs text-primary transition-colors hover:text-primary-hover focus-visible:ring-2 focus-visible:ring-primary"
            >
              {t('pinned.open')} →
            </button>
          )}
          <button
            type="button"
            onClick={editPane}
            title={t('pinned.edit')}
            aria-label={t('pinned.edit')}
            className="rounded p-1 text-text-secondary outline-none transition-colors hover:bg-surface-hover hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary"
          >
            <Pencil className="size-3.5" />
          </button>
          <button
            type="button"
            onClick={unpin}
            title={t('pinned.remove')}
            aria-label={t('pinned.remove')}
            className="rounded p-1 text-text-secondary outline-none transition-colors hover:bg-surface-hover hover:text-error focus-visible:ring-2 focus-visible:ring-primary"
          >
            <X className="size-3.5" />
          </button>
        </div>
      </div>
      <PaneChart
        events={events}
        config={pane.config}
        scope={{ type: pane.scopeType, id: pane.scopeId }}
        isLoading={isLoading}
        height={isMap ? 300 : 200}
      />
    </section>
  );
};

interface PinnedPanesFilter {
  scopeType?: PaneScopeType;
  scopeId?: string;
}

interface PinnedPanesProps {
  /** Restrict the list to a scope, e.g. the current trigger. */
  filter?: PinnedPanesFilter;
  /** Replaces the default heading. */
  header?: React.ReactNode;
  /** Replaces the default empty state when no pane matches the filter. */
  emptyState?: React.ReactNode;
  /** Shows the trigger/group badge; hide it on a page that already states the scope. */
  showScopeBadge?: boolean;
}

/** Pinned Explore panes, rendered on a trigger Overview (BEC-105, BEC-138). */
export const PinnedPanes: React.FC<PinnedPanesProps> = ({
  filter,
  header,
  emptyState,
  showScopeBadge = true,
}) => {
  const { t } = useTranslation('dashboard');
  // A scoped view reads the scope's own pane list: that is the request that
  // applies the default panes the first time an account opens the Overview.
  const isScoped = !!filter?.scopeType && !!filter.scopeId;
  const pinnedQuery = usePinnedPanes({ enabled: !isScoped });
  const scopeQuery = usePanes(filter?.scopeType ?? 'trigger', isScoped ? filter?.scopeId : undefined);
  const { data: panes, isLoading, isError } = isScoped ? scopeQuery : pinnedQuery;

  const visiblePanes = (panes ?? []).filter(
    (pane) =>
      pane.pinned &&
      (!filter?.scopeType || pane.scopeType === filter.scopeType) &&
      (!filter?.scopeId || pane.scopeId === filter.scopeId),
  );

  return (
    <section className="flex flex-col gap-3">
      {header ?? (
        <div className="flex items-center gap-2">
          <h2 className="font-semibold text-text-primary">{t('pinned.title')}</h2>
          {visiblePanes.length > 0 && (
            <span className="font-mono text-xs text-text-muted">{visiblePanes.length}</span>
          )}
        </div>
      )}

      {isLoading ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Skeleton className="h-56 w-full rounded-lg" />
          <Skeleton className="h-56 w-full rounded-lg" />
        </div>
      ) : isError ? (
        <p className="rounded-lg border border-border bg-surface px-4 py-6 text-center text-sm text-text-muted">
          {t('pinned.error')}
        </p>
      ) : visiblePanes.length === 0 ? (
        emptyState ?? (
          <div className="rounded-lg border border-dashed border-border bg-surface px-5 py-8">
            <EmptyState
              title={t('pinned.emptyTitle')}
              description={t('pinned.emptyDescription')}
            />
          </div>
        )
      ) : (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {visiblePanes.map((pane) => (
            <PinnedPaneCard key={pane.id} pane={pane} showScopeBadge={showScopeBadge} />
          ))}
        </div>
      )}
    </section>
  );
};
