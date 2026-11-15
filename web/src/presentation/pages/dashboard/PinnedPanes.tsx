import React from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import type { Pane } from '@/domain/entities/Pane';
import { EmptyState } from '@/presentation/components/features/EmptyState';
import { PaneChart } from '@/presentation/components/features/PaneChart';
import { Badge, Skeleton } from '@/presentation/components/ui';
import { usePaneEvents, usePinnedPanes } from '@/presentation/hooks/usePanes';

const PinnedPaneCard: React.FC<{ pane: Pane }> = ({ pane }) => {
  const { t } = useTranslation(['dashboard', 'triggers']);
  const navigate = useNavigate();
  const { events, isLoading, isSampled } = usePaneEvents(pane);

  const dimensionLabel =
    pane.config.dimension === 'hour' || pane.config.dimension === 'weekday'
      ? t(`triggers:explore.dimensions.${pane.config.dimension}`)
      : pane.config.dimension;

  const openScope = () => navigate(`/trigger/${pane.scopeId}?tab=explore`);

  return (
    <section className="flex min-w-0 flex-col gap-3 rounded-lg border border-border bg-surface p-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <h3 className="truncate text-sm font-semibold text-text-primary">{pane.name}</h3>
          <p className="font-mono text-xs text-text-muted">
            {t('pinned.subtitle', {
              dimension: dimensionLabel,
              range: pane.config.range,
            })}
          </p>
        </div>
        <div className="flex items-center gap-2">
          {isSampled && <Badge variant="warning">{t('pinned.sampled')}</Badge>}
          <Badge variant="neutral">
            {pane.scopeType === 'trigger' ? t('pinned.scopeTrigger') : t('pinned.scopeGroup')}
          </Badge>
          {pane.scopeType === 'trigger' && (
            <button
              type="button"
              onClick={openScope}
              className="rounded text-xs text-primary transition-colors hover:text-primary-hover focus-visible:ring-2 focus-visible:ring-primary"
            >
              {t('pinned.open')} →
            </button>
          )}
        </div>
      </div>
      <PaneChart events={events} config={pane.config} isLoading={isLoading} height={200} />
    </section>
  );
};

/** Pinned Explore panes rendered on the dashboard Overview (BEC-105). */
export const PinnedPanes: React.FC = () => {
  const { t } = useTranslation('dashboard');
  const { data: panes, isLoading, isError } = usePinnedPanes();

  return (
    <section className="flex flex-col gap-3">
      <div className="flex items-center gap-2">
        <h2 className="font-semibold text-text-primary">{t('pinned.title')}</h2>
        {panes && panes.length > 0 && (
          <span className="font-mono text-xs text-text-muted">{panes.length}</span>
        )}
      </div>

      {isLoading ? (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          <Skeleton className="h-56 w-full rounded-lg" />
          <Skeleton className="h-56 w-full rounded-lg" />
        </div>
      ) : isError ? (
        <p className="rounded-lg border border-border bg-surface px-4 py-6 text-center text-sm text-text-muted">
          {t('pinned.error')}
        </p>
      ) : !panes || panes.length === 0 ? (
        <div className="rounded-lg border border-dashed border-border bg-surface px-5 py-8">
          <EmptyState
            title={t('pinned.emptyTitle')}
            description={t('pinned.emptyDescription')}
          />
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {panes.map((pane) => (
            <PinnedPaneCard key={pane.id} pane={pane} />
          ))}
        </div>
      )}
    </section>
  );
};
