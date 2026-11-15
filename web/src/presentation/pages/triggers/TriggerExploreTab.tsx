import { Pin, PinOff, Save, Trash2 } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams } from 'react-router-dom';
import { MetadataSchemaResponse, TriggerEvent } from '@/domain/entities/Event';
import type {
  Pane,
  PaneConfig,
  PaneInterval,
  PaneRange,
  PaneViz,
} from '@/domain/entities/Pane';
import { EmptyState } from '@/presentation/components/features/EmptyState';
import { PaneChart } from '@/presentation/components/features/PaneChart';
import { Badge, Button, Modal, toast } from '@/presentation/components/ui';
import { useConfirm } from '@/presentation/hooks/useConfirm';
import {
  useCreatePane,
  useDeletePane,
  usePanes,
  usePinPane,
  useUpdatePane,
} from '@/presentation/hooks/usePanes';
import { TimeRange } from '@/shared/constants/config';

type ExploreVisualization = 'bars' | 'donut' | 'punch' | 'table';

const VISUALIZATIONS: ExploreVisualization[] = ['bars', 'donut', 'punch', 'table'];

const VISUALIZATION_TO_VIZ: Record<ExploreVisualization, PaneViz> = {
  bars: 'bars',
  donut: 'donut',
  punch: 'punchcard',
  table: 'table',
};

// The builder only exposes four visualizations. Anything else is rendered from
// the pane's full config and left untouched when re-saving.
const VIZ_TO_VISUALIZATION: Record<PaneViz, ExploreVisualization | null> = {
  bars: 'bars',
  cols: 'bars',
  donut: 'donut',
  punchcard: 'punch',
  table: 'table',
  heatmap: null,
  line: null,
  stack: null,
  map: null,
};

// The page's selectable range drives the events it loads. Map it to the pane
// enum; ranges without an exact pane equivalent use the closest wider bucket.
const PANE_RANGE_BY_TIME_RANGE: Record<Exclude<TimeRange, 'custom'>, PaneRange> = {
  '1h': '1h',
  '6h': '6h',
  '12h': '24h',
  '24h': '24h',
  '7d': '7d',
  '30d': '30d',
  '90d': '30d',
  '6m': '30d',
  '1y': '30d',
};

const PANE_INTERVAL_BY_TIME_RANGE: Record<Exclude<TimeRange, 'custom'>, PaneInterval> = {
  '1h': '5m',
  '6h': '30m',
  '12h': '1h',
  '24h': '1h',
  '7d': '1d',
  '30d': '1d',
  '90d': '1d',
  '6m': '1d',
  '1y': '1d',
};

interface TriggerExploreTabProps {
  events: TriggerEvent[];
  metadataSchema?: MetadataSchemaResponse;
  color: string;
  isLoading: boolean;
  timeRange: TimeRange;
}

export const TriggerExploreTab: React.FC<TriggerExploreTabProps> = ({
  events,
  metadataSchema,
  color,
  isLoading,
  timeRange,
}) => {
  const { t } = useTranslation(['triggers', 'common']);
  const { id: triggerId } = useParams<{ id: string }>();
  const metadataKeys = Object.keys(metadataSchema?.fields ?? {}).sort();
  const baseDimensions = ['hour', 'weekday', ...metadataKeys];

  const [dimension, setDimension] = useState('hour');
  const [visualization, setVisualization] = useState<ExploreVisualization>('bars');
  const [activePaneId, setActivePaneId] = useState<string | null>(null);
  const [appliedConfig, setAppliedConfig] = useState<PaneConfig | null>(null);
  const [isSaveOpen, setIsSaveOpen] = useState(false);
  const [paneName, setPaneName] = useState('');
  const [pinOnSave, setPinOnSave] = useState(false);

  const { data: panes, isLoading: isLoadingPanes } = usePanes('trigger', triggerId);
  const createPane = useCreatePane();
  const updatePane = useUpdatePane();
  const deletePane = useDeletePane();
  const pinPane = usePinPane();
  const { confirm } = useConfirm();

  const isCustomRange = timeRange === 'custom';
  const paneRange: PaneRange = isCustomRange ? '24h' : PANE_RANGE_BY_TIME_RANGE[timeRange];
  const paneInterval: PaneInterval = isCustomRange ? '1h' : PANE_INTERVAL_BY_TIME_RANGE[timeRange];

  const appliedDimension = appliedConfig?.dimension;
  const dimensions =
    appliedDimension && !baseDimensions.includes(appliedDimension)
      ? [...baseDimensions, appliedDimension]
      : baseDimensions;
  const activeDimension = dimensions.includes(dimension) ? dimension : 'hour';

  const builderConfig: PaneConfig = {
    viz: VISUALIZATION_TO_VIZ[visualization],
    dimension: activeDimension,
    range: paneRange,
    interval: paneInterval,
  };
  // A freshly applied pane keeps its full config (range, interval, cross,
  // filters) until the user edits the builder, so re-saving never rewrites it.
  const chartConfig = appliedConfig ?? builderConfig;

  const activePane = panes?.find((pane) => pane.id === activePaneId) ?? null;
  const isEditing = appliedConfig !== null && activePane !== null;

  const vizLabel = (viz: PaneViz): string => {
    const builderViz = VIZ_TO_VISUALIZATION[viz];
    return builderViz ? t(`explore.visualizations.${builderViz}`) : viz;
  };

  const openSave = (pinned: boolean) => {
    setPaneName(isEditing && activePane ? activePane.name : '');
    setPinOnSave(pinned);
    setIsSaveOpen(true);
  };

  const handleSave = () => {
    if (!triggerId || !paneName.trim()) return;

    if (isEditing && activePane) {
      updatePane.mutate(
        { id: activePane.id, data: { name: paneName.trim(), config: chartConfig } },
        {
          onSuccess: (pane) => {
            setAppliedConfig(pane.config);
            setIsSaveOpen(false);
            setPaneName('');
            toast.success(t('explore.panes.updateSuccess'));
          },
          onError: () => toast.error(t('explore.panes.updateError')),
        },
      );
      return;
    }

    createPane.mutate(
      {
        scopeType: 'trigger',
        scopeId: triggerId,
        name: paneName.trim(),
        config: chartConfig,
        pinned: pinOnSave,
      },
      {
        onSuccess: (pane) => {
          setActivePaneId(pane.id);
          setAppliedConfig(pane.config);
          setIsSaveOpen(false);
          setPaneName('');
          setPinOnSave(false);
          toast.success(t('explore.panes.saveSuccess'));
        },
        onError: () => toast.error(t('explore.panes.saveError')),
      },
    );
  };

  const applyPane = (pane: Pane) => {
    setActivePaneId(pane.id);
    setAppliedConfig(pane.config);
    setDimension(pane.config.dimension);
    const builderViz = VIZ_TO_VISUALIZATION[pane.config.viz];
    if (builderViz) setVisualization(builderViz);
  };

  const togglePin = (pane: Pane) => {
    pinPane.mutate(
      { id: pane.id, pinned: !pane.pinned },
      {
        onSuccess: () =>
          toast.success(
            pane.pinned ? t('explore.panes.unpinSuccess') : t('explore.panes.pinSuccess'),
          ),
        onError: () => toast.error(t('explore.panes.pinError')),
      },
    );
  };

  const handlePinCurrent = () => {
    if (activePane) {
      togglePin(activePane);
      return;
    }
    // Nothing saved yet: saving pinned is the only way to pin this config.
    openSave(true);
  };

  const removePane = async (pane: Pane) => {
    const confirmed = await confirm({
      title: t('explore.panes.deleteTitle'),
      message: t('explore.panes.deleteMessage', { name: pane.name }),
      confirmText: t('common:actions.delete'),
      cancelText: t('common:actions.cancel'),
      variant: 'danger',
    });
    if (!confirmed) return;

    deletePane.mutate(pane.id, {
      onSuccess: () => {
        if (activePaneId === pane.id) {
          setActivePaneId(null);
          setAppliedConfig(null);
        }
        toast.success(t('explore.panes.deleteSuccess'));
      },
      onError: () => toast.error(t('explore.panes.deleteError')),
    });
  };

  const handleDimensionChange = (value: string) => {
    setDimension(value);
    setActivePaneId(null);
    setAppliedConfig(null);
  };

  const handleVisualizationChange = (value: ExploreVisualization) => {
    setVisualization(value);
    setActivePaneId(null);
    setAppliedConfig(null);
  };

  const canSave = !!triggerId && !isCustomRange;
  const canPin = !!triggerId && !pinPane.isPending && (!!activePane || !isCustomRange);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-3 rounded-xl border border-border bg-surface p-4">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
          <div>
            <h2 className="text-sm font-semibold text-text-primary">{t('explore.title')}</h2>
            <p className="text-xs text-text-muted">
              {t('explore.subtitle', { count: events.length })}
            </p>
          </div>
          <div className="flex flex-wrap items-end gap-3">
            {visualization !== 'punch' && (
              <label className="flex flex-col gap-1">
                <span className="text-xs uppercase tracking-widest text-text-muted">
                  {t('explore.dimension')}
                </span>
                <select
                  value={activeDimension}
                  onChange={(event) => handleDimensionChange(event.target.value)}
                  className="rounded-lg border border-border bg-background px-2.5 py-1.5 font-mono text-xs text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
                >
                  {dimensions.map((key) => (
                    <option key={key} value={key}>
                      {key === 'hour' || key === 'weekday'
                        ? t(`explore.dimensions.${key}`)
                        : key}
                    </option>
                  ))}
                </select>
              </label>
            )}
            <label className="flex flex-col gap-1">
              <span className="text-xs uppercase tracking-widest text-text-muted">
                {t('explore.visualization')}
              </span>
              <select
                value={visualization}
                onChange={(event) =>
                  handleVisualizationChange(event.target.value as ExploreVisualization)
                }
                className="rounded-lg border border-border bg-background px-2.5 py-1.5 font-mono text-xs text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
              >
                {VISUALIZATIONS.map((value) => (
                  <option key={value} value={value}>
                    {t(`explore.visualizations.${value}`)}
                  </option>
                ))}
              </select>
            </label>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button
            variant="outline"
            icon={<Save className="size-4" />}
            onClick={() => openSave(false)}
            disabled={!canSave}
          >
            {isEditing ? t('explore.panes.update') : t('explore.panes.save')}
          </Button>
          <Button
            variant="outline"
            icon={activePane?.pinned ? <PinOff className="size-4" /> : <Pin className="size-4" />}
            onClick={handlePinCurrent}
            disabled={!canPin}
          >
            {activePane?.pinned ? t('explore.panes.unpin') : t('explore.panes.pin')}
          </Button>
          {activePane && (
            <span className="text-xs text-text-muted">
              {t('explore.panes.active', { name: activePane.name })}
            </span>
          )}
          {isCustomRange && (
            <span className="text-xs text-text-muted">{t('explore.panes.customRange')}</span>
          )}
        </div>
      </div>

      <div className="rounded-xl border border-border bg-surface p-4">
        {!isLoading && events.length === 0 ? (
          <EmptyState
            title={t('explore.emptyTitle')}
            description={t('explore.emptyDescription')}
          />
        ) : (
          <PaneChart
            events={events}
            config={chartConfig}
            color={color}
            isLoading={isLoading}
          />
        )}
      </div>

      <section className="flex flex-col gap-3 rounded-xl border border-border bg-surface p-4">
        <div className="flex items-center justify-between gap-2">
          <h2 className="text-sm font-semibold text-text-primary">{t('explore.panes.title')}</h2>
          {panes && panes.length > 0 && (
            <span className="font-mono text-xs text-text-muted">{panes.length}</span>
          )}
        </div>

        {isLoadingPanes ? (
          <p className="py-4 text-center text-sm text-text-muted">{t('explore.panes.loading')}</p>
        ) : !panes || panes.length === 0 ? (
          <p className="py-4 text-sm text-text-muted">{t('explore.panes.empty')}</p>
        ) : (
          <ul className="flex flex-col divide-y divide-border">
            {panes.map((pane) => (
              <li key={pane.id} className="flex flex-wrap items-center gap-2 py-2">
                <button
                  type="button"
                  onClick={() => applyPane(pane)}
                  aria-pressed={activePaneId === pane.id}
                  className={`min-w-0 truncate rounded text-left font-mono text-xs outline-none focus-visible:ring-2 focus-visible:ring-primary ${
                    activePaneId === pane.id
                      ? 'text-primary'
                      : 'text-text-primary hover:underline'
                  }`}
                >
                  {pane.name}
                </button>
                <span className="text-xs text-text-muted">
                  {t('explore.panes.summary', {
                    dimension:
                      pane.config.dimension === 'hour' || pane.config.dimension === 'weekday'
                        ? t(`explore.dimensions.${pane.config.dimension}`)
                        : pane.config.dimension,
                    viz: vizLabel(pane.config.viz),
                    range: pane.config.range,
                  })}
                </span>
                {pane.pinned && <Badge variant="success">{t('explore.panes.pinned')}</Badge>}
                <div className="flex-1" />
                <button
                  type="button"
                  onClick={() => togglePin(pane)}
                  title={pane.pinned ? t('explore.panes.unpin') : t('explore.panes.pin')}
                  aria-label={pane.pinned ? t('explore.panes.unpin') : t('explore.panes.pin')}
                  aria-pressed={pane.pinned}
                  className="rounded p-1 text-text-secondary outline-none transition-colors hover:bg-surface-hover hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary"
                >
                  {pane.pinned ? <PinOff className="size-3.5" /> : <Pin className="size-3.5" />}
                </button>
                <button
                  type="button"
                  onClick={() => void removePane(pane)}
                  title={t('explore.panes.delete')}
                  aria-label={t('explore.panes.delete')}
                  className="rounded p-1 text-text-secondary outline-none transition-colors hover:bg-surface-hover hover:text-error focus-visible:ring-2 focus-visible:ring-primary"
                >
                  <Trash2 className="size-3.5" />
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>

      <Modal
        open={isSaveOpen}
        onOpenChange={setIsSaveOpen}
        title={isEditing ? t('explore.panes.updateTitle') : t('explore.panes.saveTitle')}
        description={
          isEditing ? t('explore.panes.updateDescription') : t('explore.panes.saveDescription')
        }
        footer={
          <>
            <Button variant="ghost" onClick={() => setIsSaveOpen(false)}>
              {t('common:actions.cancel')}
            </Button>
            <Button
              onClick={handleSave}
              isLoading={createPane.isPending || updatePane.isPending}
              disabled={!paneName.trim()}
            >
              {isEditing ? t('explore.panes.update') : t('common:actions.save')}
            </Button>
          </>
        }
      >
        <div className="flex flex-col gap-4">
          <label className="flex flex-col gap-1">
            <span className="text-xs uppercase tracking-widest text-text-muted">
              {t('explore.panes.nameLabel')}
            </span>
            <input
              type="text"
              value={paneName}
              onChange={(event) => setPaneName(event.target.value)}
              placeholder={t('explore.panes.namePlaceholder')}
              maxLength={100}
              autoFocus
              className="rounded-lg border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none placeholder:text-text-muted focus-visible:ring-2 focus-visible:ring-primary"
            />
          </label>
          {!isEditing && (
            <label className="flex items-center gap-3 text-sm text-text-secondary">
              <input
                type="checkbox"
                checked={pinOnSave}
                onChange={(event) => setPinOnSave(event.target.checked)}
                className="size-4 rounded border-border bg-background accent-primary focus-visible:ring-2 focus-visible:ring-primary"
              />
              {t('explore.panes.pinOnSave')}
            </label>
          )}
        </div>
      </Modal>
    </div>
  );
};
