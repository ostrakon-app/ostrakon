import {
  closestCenter,
  DndContext,
  PointerSensor,
  useSensor,
  useSensors,
  type DragEndEvent,
} from '@dnd-kit/core';
import { arrayMove, rectSortingStrategy, SortableContext, useSortable } from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import { GripVertical, Maximize2, Minimize2, Pencil, X } from 'lucide-react';
import React, { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import type { Pane, PaneScopeType, PaneWindow } from '@/domain/entities/Pane';
import { EmptyState } from '@/presentation/components/features/EmptyState';
import { PaneChart } from '@/presentation/components/features/PaneChart';
import { Badge, Skeleton } from '@/presentation/components/ui';
import { useConfirm } from '@/presentation/hooks/useConfirm';
import {
  useDeletePane,
  usePanes,
  useAccountPanes,
  useReorderPanes,
  useSetPaneWidth,
} from '@/presentation/hooks/usePanes';
import { dimensionLabelKey } from '@/presentation/pages/triggers/exploreData';

interface PinnedPaneCardProps {
  pane: Pane;
  showScopeBadge: boolean;
  pageWindow?: PaneWindow;
  pageRangeLabel: string;
  /** Present when the card can be reordered (scoped view): moves it by one place. */
  onMove?: (direction: -1 | 1) => void;
}

const PinnedPaneCard: React.FC<PinnedPaneCardProps> = ({
  pane,
  showScopeBadge,
  pageWindow,
  pageRangeLabel,
  onMove,
}) => {
  const { t } = useTranslation(['dashboard', 'triggers']);
  const navigate = useNavigate();

  const deletePane = useDeletePane();
  const { confirm } = useConfirm();
  const setWidth = useSetPaneWidth();
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: pane.id, disabled: !onMove });

  // A keyboard move reorders the DOM: give the focus back to the handle.
  const handleRef = useRef<HTMLButtonElement | null>(null);
  const refocus = useRef(false);
  useEffect(() => {
    if (refocus.current) {
      refocus.current = false;
      handleRef.current?.focus();
    }
  });
  const onHandleKeyDown = (event: React.KeyboardEvent) => {
    const direction =
      event.key === 'ArrowUp' || event.key === 'ArrowLeft'
        ? -1
        : event.key === 'ArrowDown' || event.key === 'ArrowRight'
          ? 1
          : 0;
    if (!direction || !onMove) return;
    event.preventDefault();
    refocus.current = true;
    onMove(direction);
  };
  const isFull = pane.width === 'full';
  const toggleWidth = () =>
    setWidth.mutate(
      { id: pane.id, width: isFull ? 'half' : 'full' },
      { onError: () => toast.error(t('pinned.widthError')) },
    );

  const labelKey = dimensionLabelKey(pane.config.dimension);
  const dimensionLabel = labelKey ? t(`triggers:${labelKey}`) : pane.config.dimension;
  const isMap = pane.config.viz === 'map';

  // Open and the pencil both land on the pane in edit mode.
  const editPane = () => navigate(`/${pane.scopeType}/${pane.scopeId}?tab=explore&pane=${pane.id}`);
  const removePane = async () => {
    const confirmed = await confirm({
      title: t('triggers:explore.panes.deleteTitle'),
      message: t('triggers:explore.panes.deleteMessage', { name: pane.name }),
      confirmText: t('triggers:explore.panes.delete'),
      variant: 'danger',
    });
    if (!confirmed) return;
    deletePane.mutate(pane.id, {
      onSuccess: () => toast.success(t('triggers:explore.panes.deleteSuccess')),
      onError: () => toast.error(t('triggers:explore.panes.deleteError')),
    });
  };

  return (
    <section
      ref={setNodeRef}
      style={{ transform: CSS.Translate.toString(transform), transition }}
      className={`border-border bg-surface relative flex min-w-0 flex-col gap-3 rounded-lg border p-4${
        isFull ? ' sm:col-span-2' : ''
      }${isDragging ? ' z-10 opacity-80 shadow-lg' : ''}`}
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="flex min-w-0 items-start gap-1">
          {onMove && (
            <button
              type="button"
              ref={(node) => {
                handleRef.current = node;
                setActivatorNodeRef(node);
              }}
              {...attributes}
              {...listeners}
              onKeyDown={onHandleKeyDown}
              title={t('pinned.move')}
              aria-label={t('pinned.move')}
              aria-describedby={undefined}
              className="text-text-secondary hover:bg-surface-hover hover:text-text-primary focus-visible:ring-primary mt-px -ml-1 cursor-grab touch-none rounded p-0.5 transition-colors outline-none focus-visible:ring-2 active:cursor-grabbing"
            >
              <GripVertical className="size-4" />
            </button>
          )}
          <div className="min-w-0">
            <h3 className="text-text-primary truncate text-sm font-semibold">{pane.name}</h3>
            <p className="text-text-secondary font-mono text-xs">
              {isMap
                ? t('triggers:explore.map.subtitle')
                : t('pinned.subtitle', {
                    dimension: dimensionLabel,
                    range: pane.config.range ?? pageRangeLabel,
                  })}
            </p>
          </div>
        </div>
        <div className="flex items-center gap-2">
          {pane.config.range && (
            <Badge variant="neutral" title={t('pinned.fixedHint')}>
              {t('pinned.fixed', { range: pane.config.range })}
            </Badge>
          )}
          {showScopeBadge && (
            <Badge variant="neutral">
              {pane.scopeType === 'trigger' ? t('pinned.scopeTrigger') : t('pinned.scopeGroup')}
            </Badge>
          )}
          {pane.scopeType === 'trigger' && (
            <button
              type="button"
              onClick={editPane}
              className="text-primary-text hover:text-primary-hover focus-visible:ring-primary rounded text-xs transition-colors focus-visible:ring-2"
            >
              {t('pinned.open')} →
            </button>
          )}
          <button
            type="button"
            onClick={toggleWidth}
            title={isFull ? t('pinned.widthHalf') : t('pinned.widthFull')}
            aria-label={isFull ? t('pinned.widthHalf') : t('pinned.widthFull')}
            aria-pressed={isFull}
            className="text-text-secondary hover:bg-surface-hover hover:text-text-primary focus-visible:ring-primary hidden rounded p-1 transition-colors outline-none focus-visible:ring-2 sm:block"
          >
            {isFull ? <Minimize2 className="size-3.5" /> : <Maximize2 className="size-3.5" />}
          </button>
          <button
            type="button"
            onClick={editPane}
            title={t('pinned.edit')}
            aria-label={t('pinned.edit')}
            className="text-text-secondary hover:bg-surface-hover hover:text-text-primary focus-visible:ring-primary rounded p-1 transition-colors outline-none focus-visible:ring-2"
          >
            <Pencil className="size-3.5" />
          </button>
          <button
            type="button"
            onClick={() => void removePane()}
            title={t('pinned.remove')}
            aria-label={t('pinned.remove')}
            className="text-text-secondary hover:bg-surface-hover hover:text-error focus-visible:ring-primary rounded p-1 transition-colors outline-none focus-visible:ring-2"
          >
            <X className="size-3.5" />
          </button>
        </div>
      </div>
      <PaneChart
        config={pane.config}
        scope={{ type: pane.scopeType, id: pane.scopeId }}
        pageWindow={pageWindow}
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
  /** Window of the page: panes without their own range follow it. Defaults to 24h. */
  pageWindow?: PaneWindow;
  /** Label of that window (`7d`, a custom span), shown in the pane subtitles. */
  pageRangeLabel?: string;
}

/** Pinned Explore panes, rendered on a trigger Overview (BEC-105, BEC-138). */
export const PinnedPanes: React.FC<PinnedPanesProps> = ({
  filter,
  header,
  emptyState,
  showScopeBadge = true,
  pageWindow,
  pageRangeLabel = '24h',
}) => {
  const { t } = useTranslation('dashboard');
  // A scoped view reads the scope's own pane list: that is the request that
  // applies the default panes the first time an account opens the Overview.
  const isScoped = !!filter?.scopeType && !!filter.scopeId;
  const accountQuery = useAccountPanes({ enabled: !isScoped });
  const scopeQuery = usePanes(
    filter?.scopeType ?? 'trigger',
    isScoped ? filter?.scopeId : undefined,
  );
  const { data: panes, isLoading, isError } = isScoped ? scopeQuery : accountQuery;

  const reorder = useReorderPanes();
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 4 } }));

  const visiblePanes = (panes ?? []).filter(
    (pane) =>
      (!filter?.scopeType || pane.scopeType === filter.scopeType) &&
      (!filter?.scopeId || pane.scopeId === filter.scopeId),
  );

  const saveOrder = (ids: string[]) => {
    if (!isScoped || !filter?.scopeType || !filter.scopeId) return;
    reorder.mutate(
      { scopeType: filter.scopeType, scopeId: filter.scopeId, ids },
      { onError: () => toast.error(t('pinned.reorderError')) },
    );
  };
  const onDragEnd = ({ active, over }: DragEndEvent) => {
    if (!over || active.id === over.id) return;
    const ids = visiblePanes.map((pane) => pane.id);
    saveOrder(arrayMove(ids, ids.indexOf(String(active.id)), ids.indexOf(String(over.id))));
  };
  const moveBy = (index: number, direction: -1 | 1) => {
    const target = index + direction;
    if (target < 0 || target >= visiblePanes.length) return;
    saveOrder(
      arrayMove(
        visiblePanes.map((pane) => pane.id),
        index,
        target,
      ),
    );
  };

  return (
    <section className="flex flex-col gap-3">
      {header ?? (
        <div className="flex items-center gap-2">
          <h2 className="text-text-primary font-semibold">{t('pinned.title')}</h2>
          {visiblePanes.length > 0 && (
            <span className="text-text-secondary font-mono text-xs">{visiblePanes.length}</span>
          )}
        </div>
      )}

      {isLoading ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Skeleton className="h-56 w-full rounded-lg" />
          <Skeleton className="h-56 w-full rounded-lg" />
        </div>
      ) : isError ? (
        <p className="border-border bg-surface text-text-secondary rounded-lg border px-4 py-6 text-center text-sm">
          {t('pinned.error')}
        </p>
      ) : visiblePanes.length === 0 ? (
        (emptyState ?? (
          <div className="border-border bg-surface rounded-lg border border-dashed px-5 py-8">
            <EmptyState title={t('pinned.emptyTitle')} description={t('pinned.emptyDescription')} />
          </div>
        ))
      ) : (
        <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={onDragEnd}>
          <SortableContext
            items={visiblePanes.map((pane) => pane.id)}
            strategy={rectSortingStrategy}
          >
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              {visiblePanes.map((pane, index) => (
                <PinnedPaneCard
                  key={pane.id}
                  pane={pane}
                  showScopeBadge={showScopeBadge}
                  pageWindow={pageWindow}
                  pageRangeLabel={pageRangeLabel}
                  onMove={isScoped ? (direction) => moveBy(index, direction) : undefined}
                />
              ))}
            </div>
          </SortableContext>
        </DndContext>
      )}
    </section>
  );
};
