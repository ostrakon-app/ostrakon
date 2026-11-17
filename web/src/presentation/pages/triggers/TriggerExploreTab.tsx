import { Pencil, Pin, PinOff, Save, Trash2 } from 'lucide-react';
import React, { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams, useSearchParams } from 'react-router-dom';
import { MetadataSchemaResponse, TriggerEvent } from '@/domain/entities/Event';
import type {
  Pane,
  PaneConfig,
  PaneInterval,
  PaneRange,
  PaneScopeType,
  PaneViz,
  PaneWindow,
} from '@/domain/entities/Pane';
import { pageRangeLabel, pageRangeWindow } from '@/domain/models/pageRange';
import { EmptyState } from '@/presentation/components/features/EmptyState';
import { PaneChart } from '@/presentation/components/features/PaneChart';
import { Button, toast } from '@/presentation/components/ui';
import { useConfirm } from '@/presentation/hooks/useConfirm';
import { usePageRange } from '@/presentation/hooks/usePageRange';
import {
  useCreatePane,
  useDeletePane,
  usePanes,
  usePinPane,
  useUpdatePane,
} from '@/presentation/hooks/usePanes';
import { TimeRange } from '@/shared/constants/config';
import {
  COUNTRY_DIMENSION,
  defaultVisualization,
  dimensionLabelKey,
  visualizationsFor,
  type ExploreVisualization,
} from './exploreData';

const VISUALIZATION_TO_VIZ: Record<ExploreVisualization, PaneViz> = {
  bars: 'bars',
  donut: 'donut',
  punch: 'punchcard',
  table: 'table',
  line: 'line',
  heatmap: 'heatmap',
  stack: 'stack',
  map: 'map',
};

// `cols` is rendered as bars.
const VIZ_TO_VISUALIZATION: Record<PaneViz, ExploreVisualization> = {
  bars: 'bars',
  cols: 'bars',
  donut: 'donut',
  punchcard: 'punch',
  table: 'table',
  line: 'line',
  heatmap: 'heatmap',
  stack: 'stack',
  map: 'map',
};

// Interval stored with a new pane, from the range the page loads.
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

const PANE_RANGES: PaneRange[] = ['1h', '6h', '24h', '7d', '30d'];

const CROSS_ONLY: ExploreVisualization[] = ['heatmap', 'stack'];

const chipClassName = (active: boolean): string =>
  `rounded-full border px-2.5 py-1 font-mono text-xs outline-none transition-colors focus-visible:ring-2 focus-visible:ring-primary ${
    active
      ? 'border-primary bg-primary/10 text-primary'
      : 'border-border text-text-secondary hover:border-border-strong hover:text-text-primary'
  }`;

const ChipRow: React.FC<{ label: string; children: React.ReactNode }> = ({
  label,
  children,
}) => (
  <div className="flex flex-wrap items-center gap-1.5">
    <span className="w-[84px] shrink-0 text-xs uppercase tracking-wider text-text-muted">
      {label}
    </span>
    {children}
  </div>
);

const Chip: React.FC<{
  active: boolean;
  onClick: () => void;
  children: React.ReactNode;
  title?: string;
}> = ({ active, onClick, children, title }) => (
  <button
    type="button"
    onClick={onClick}
    aria-pressed={active}
    title={title}
    className={chipClassName(active)}
  >
    {children}
  </button>
);

interface SavedPaneCardProps {
  pane: Pane;
  color: string;
  isActive: boolean;
  pageWindow: PaneWindow;
  pageRangeLabel: string;
  onEdit: () => void;
  onPin: () => void;
  onRemove: () => void;
}

const SavedPaneCard: React.FC<SavedPaneCardProps> = ({
  pane,
  color,
  isActive,
  pageWindow,
  pageRangeLabel,
  onEdit,
  onPin,
  onRemove,
}) => {
  const { t } = useTranslation('triggers');

  const dimensionLabel = (key: string) => {
    const labelKey = dimensionLabelKey(key);
    return labelKey ? t(labelKey) : key;
  };

  const vizLabel = (viz: PaneViz): string => t(`explore.visualizations.${VIZ_TO_VISUALIZATION[viz]}`);

  return (
    <article
      className={`flex min-w-0 flex-col gap-3 rounded-lg border bg-surface p-4 ${
        pane.config.viz === 'map' ? 'col-span-full ' : ''
      }${isActive ? 'border-primary' : 'border-border'}`}
    >
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <h3 className="truncate text-sm font-semibold text-text-primary">{pane.name}</h3>
          <p className="font-mono text-xs text-text-muted">
            {pane.config.viz === 'map'
              ? t('explore.map.subtitle')
              : t('explore.panes.summary', {
                  dimension: dimensionLabel(pane.config.dimension),
                  viz: vizLabel(pane.config.viz),
                  range: pane.config.range ?? pageRangeLabel,
                })}
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-1">
          <button
            type="button"
            onClick={onPin}
            title={pane.pinned ? t('explore.panes.unpin') : t('explore.panes.pin')}
            aria-label={pane.pinned ? t('explore.panes.unpin') : t('explore.panes.pin')}
            aria-pressed={pane.pinned}
            className="rounded p-1 text-text-secondary outline-none transition-colors hover:bg-surface-hover hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary"
          >
            {pane.pinned ? <PinOff className="size-3.5" /> : <Pin className="size-3.5" />}
          </button>
          <button
            type="button"
            onClick={onEdit}
            title={t('explore.panes.edit')}
            aria-label={t('explore.panes.edit')}
            className="rounded p-1 text-text-secondary outline-none transition-colors hover:bg-surface-hover hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary"
          >
            <Pencil className="size-3.5" />
          </button>
          <button
            type="button"
            onClick={onRemove}
            title={t('explore.panes.delete')}
            aria-label={t('explore.panes.delete')}
            className="rounded p-1 text-text-secondary outline-none transition-colors hover:bg-surface-hover hover:text-error focus-visible:ring-2 focus-visible:ring-primary"
          >
            <Trash2 className="size-3.5" />
          </button>
        </div>
      </div>
      <PaneChart
        config={pane.config}
        color={color}
        scope={{ type: pane.scopeType, id: pane.scopeId }}
        pageWindow={pageWindow}
        height={200}
      />
    </article>
  );
};

interface TriggerExploreTabProps {
  events: TriggerEvent[];
  metadataSchema?: MetadataSchemaResponse;
  color: string;
  isLoading: boolean;
  timeRange: TimeRange;
  /**
   * Pane scope. Defaults to the trigger in the route; a group page passes
   * `{ type: 'group', id }` so the same builder saves group-scoped panes.
   */
  scope?: { type: PaneScopeType; id: string };
}

export const TriggerExploreTab: React.FC<TriggerExploreTabProps> = ({
  events,
  metadataSchema,
  color,
  isLoading,
  timeRange,
  scope,
}) => {
  const { t } = useTranslation(['triggers', 'common']);
  const { id: routeId } = useParams<{ id: string }>();
  const [searchParams, setSearchParams] = useSearchParams();
  const scopeType = scope?.type ?? 'trigger';
  const scopeId = scope?.id ?? routeId;
  const metadataKeys = Object.keys(metadataSchema?.fields ?? {}).sort();
  const baseDimensions = ['hour', 'weekday', COUNTRY_DIMENSION, ...metadataKeys];

  const [dimension, setDimension] = useState('hour');
  const [cross, setCross] = useState<string | null>(null);
  // Explicit range of the pane being built; null = follow the page.
  const [rangeOverride, setRangeOverride] = useState<PaneRange | null>(null);
  const [visualization, setVisualization] = useState<ExploreVisualization>('bars');
  const [paneName, setPaneName] = useState('');
  const [activePaneId, setActivePaneId] = useState<string | null>(null);
  const [appliedConfig, setAppliedConfig] = useState<PaneConfig | null>(null);
  const nameInputRef = useRef<HTMLInputElement>(null);
  const builderRef = useRef<HTMLElement>(null);

  const { data: panes, isLoading: isLoadingPanes } = usePanes(scopeType, scopeId);
  const createPane = useCreatePane();
  const updatePane = useUpdatePane();
  const deletePane = useDeletePane();
  const pinPane = usePinPane();
  const { confirm } = useConfirm();
  const pageRange = usePageRange();
  const pageWindow = pageRangeWindow(pageRange);

  const isCustomRange = timeRange === 'custom';
  const paneInterval: PaneInterval = isCustomRange ? '1h' : PANE_INTERVAL_BY_TIME_RANGE[timeRange];

  // Dimensions the applied pane uses stay selectable even when the metadata
  // schema no longer lists them.
  const extraDimensions = [appliedConfig?.dimension, appliedConfig?.cross].filter(
    (value): value is string => !!value && !baseDimensions.includes(value),
  );
  const dimensions = [...baseDimensions, ...extraDimensions];

  const activeDimension = dimensions.includes(dimension) ? dimension : 'hour';
  const activeCross =
    cross && dimensions.includes(cross) && cross !== activeDimension ? cross : null;
  // `@country` is never offered as a breakdown: the map and its sibling views are X-only.
  const crossOptions = dimensions.filter(
    (key) => key !== activeDimension && key !== COUNTRY_DIMENSION,
  );

  const builderViz = VISUALIZATION_TO_VIZ[visualization];
  const builderConfig: PaneConfig = {
    viz: builderViz,
    dimension: activeDimension,
    ...(activeCross ? { cross: activeCross } : {}),
    ...(rangeOverride ? { range: rangeOverride } : {}),
    interval: paneInterval,
  };
  // A freshly applied pane keeps its full config (range, interval, cross,
  // filters) until the user edits the builder, so re-saving never rewrites it.
  const chartConfig = appliedConfig ?? builderConfig;

  // The Overview pencil links here with `?pane=<id>`: load that pane in the
  // builder once the list is in, then drop the param.
  const requestedPaneId = searchParams.get('pane');
  useEffect(() => {
    if (!requestedPaneId || !panes) return;
    const requested = panes.find((pane) => pane.id === requestedPaneId);
    if (requested) applyPane(requested);
    const next = new URLSearchParams(searchParams);
    next.delete('pane');
    setSearchParams(next, { replace: true });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [requestedPaneId, panes]);

  const activePane = panes?.find((pane) => pane.id === activePaneId) ?? null;
  const isEditing = appliedConfig !== null && activePane !== null;

  const dimensionLabel = (key: string) => {
    const labelKey = dimensionLabelKey(key);
    return labelKey ? t(labelKey) : key;
  };

  const vizLabel = (viz: PaneViz): string => t(`explore.visualizations.${VIZ_TO_VISUALIZATION[viz]}`);

  const autoTitle = activeCross
    ? t('explore.autoTitle.cross', {
        x: dimensionLabel(activeDimension),
        y: dimensionLabel(activeCross),
      })
    : visualization === 'punch'
      ? t('explore.autoTitle.punch')
      : t('explore.autoTitle.by', { dimension: dimensionLabel(activeDimension) });

  const paneTitle = paneName.trim() || autoTitle;
  const liveSummary =
    builderViz === 'map'
      ? t('explore.map.subtitle')
      : t('explore.panes.summary', {
          dimension: dimensionLabel(activeDimension),
          viz: vizLabel(builderViz),
          range: rangeOverride ?? pageRangeLabel(pageRange),
        });

  const focusBuilder = () => {
    builderRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'start' });
    nameInputRef.current?.focus();
  };

  const handleSave = () => {
    if (!scopeId) return;
    const name = paneTitle;

    if (isEditing && activePane) {
      updatePane.mutate(
        { id: activePane.id, data: { name, config: chartConfig } },
        {
          onSuccess: (pane) => {
            setAppliedConfig(pane.config);
            setPaneName(pane.name);
            toast.success(t('explore.panes.updateSuccess'));
          },
          onError: () => toast.error(t('explore.panes.updateError')),
        },
      );
      return;
    }

    createPane.mutate(
      {
        scopeType,
        scopeId,
        name,
        config: chartConfig,
        pinned: false,
      },
      {
        onSuccess: (pane) => {
          setActivePaneId(pane.id);
          setAppliedConfig(pane.config);
          setPaneName(pane.name);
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
    setCross(pane.config.cross ?? null);
    setPaneName(pane.name);
    setVisualization(VIZ_TO_VISUALIZATION[pane.config.viz]);
    setRangeOverride(pane.config.range ?? null);
  };

  const editPane = (pane: Pane) => {
    applyPane(pane);
    builderRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'start' });
    nameInputRef.current?.focus();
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
    if (!scopeId) return;
    // Nothing saved yet: pinning creates the pane in one step.
    createPane.mutate(
      {
        scopeType,
        scopeId,
        name: paneTitle,
        config: chartConfig,
        pinned: true,
      },
      {
        onSuccess: (pane) => {
          setActivePaneId(pane.id);
          setAppliedConfig(pane.config);
          setPaneName(pane.name);
          toast.success(t('explore.panes.pinSuccess'));
        },
        onError: () => toast.error(t('explore.panes.pinError')),
      },
    );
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

  const resetApplied = () => {
    setRangeOverride(null);
    setPaneName('');
    setActivePaneId(null);
    setAppliedConfig(null);
  };

  const handleDimensionChange = (value: string) => {
    setDimension(value);
    const nextCross = cross === value ? null : cross;
    if (nextCross !== cross) setCross(nextCross);
    // `@country` proposes the map first. A map cannot follow another dimension,
    // and a cross-only viz cannot survive losing its cross: both fall back to
    // the default so the builder and the saved config agree with PaneChart.
    const lostCross = nextCross !== cross && CROSS_ONLY.includes(visualization);
    if (value === COUNTRY_DIMENSION && !nextCross) {
      setVisualization('map');
    } else if (visualization === 'map' || lostCross) {
      setVisualization(defaultVisualization(value, nextCross));
    }
    resetApplied();
  };

  const handleCrossChange = (value: string | null) => {
    setCross(value);
    if (!visualizationsFor(activeDimension, value).includes(visualization)) {
      setVisualization(defaultVisualization(activeDimension, value));
    }
    resetApplied();
  };

  // The range is the one setting an existing pane keeps editing in place: the
  // applied config follows, so Update pane saves it (back to the page included).
  const handleRangeChange = (value: PaneRange | null) => {
    setRangeOverride(value);
    if (appliedConfig) setAppliedConfig({ ...appliedConfig, range: value ?? undefined });
  };

  const handleVisualizationChange = (value: ExploreVisualization) => {
    setVisualization(value);
    resetApplied();
  };

  const vizOptions = visualizationsFor(activeDimension, activeCross);
  const canSave = !!scopeId;
  const canPin = !!scopeId && !pinPane.isPending;

  return (
    <div className="flex flex-col gap-4">
      <section
        ref={builderRef}
        className="flex flex-col gap-3 rounded-lg border border-border bg-surface p-4"
      >
        <div>
          <h2 className="text-sm font-semibold text-text-primary">{t('explore.title')}</h2>
          <p className="text-xs text-text-muted">
            {t('explore.subtitle')}
          </p>
        </div>

        <div className="flex flex-col gap-2">
          <ChipRow label={t('explore.show')}>
            {dimensions.map((key) => (
              <Chip
                key={key}
                active={activeDimension === key}
                onClick={() => handleDimensionChange(key)}
              >
                {dimensionLabel(key)}
              </Chip>
            ))}
          </ChipRow>

          <ChipRow label={t('explore.crossWith')}>
            <Chip active={!activeCross} onClick={() => handleCrossChange(null)}>
              {t('explore.crossNone')}
            </Chip>
            {crossOptions.map((key) => (
              <Chip
                key={key}
                active={activeCross === key}
                onClick={() => handleCrossChange(key)}
              >
                {dimensionLabel(key)}
              </Chip>
            ))}
          </ChipRow>

          <ChipRow label={t('explore.as')}>
            {vizOptions.map((value) => (
              <Chip
                key={value}
                active={visualization === value}
                onClick={() => handleVisualizationChange(value)}
              >
                {t(`explore.visualizations.${value}`)}
              </Chip>
            ))}
          </ChipRow>

          <ChipRow label={t('explore.range')}>
            <Chip
              active={!rangeOverride}
              onClick={() => handleRangeChange(null)}
              title={t('explore.rangeFollowHint')}
            >
              {t('explore.rangeFollow')}
            </Chip>
            {PANE_RANGES.map((value) => (
              <Chip
                key={value}
                active={rangeOverride === value}
                onClick={() => handleRangeChange(value)}
              >
                {value}
              </Chip>
            ))}
          </ChipRow>

          <label className="flex flex-wrap items-center gap-1.5">
            <span className="w-[84px] shrink-0 text-xs uppercase tracking-wider text-text-muted">
              {t('explore.name')}
            </span>
            <input
              ref={nameInputRef}
              type="text"
              value={paneName}
              onChange={(event) => setPaneName(event.target.value)}
              placeholder={autoTitle}
              aria-label={t('explore.name')}
              maxLength={100}
              className="min-w-[180px] max-w-sm flex-1 rounded-md border border-border bg-background px-2.5 py-1.5 text-sm text-text-primary outline-none placeholder:text-text-muted focus-visible:ring-2 focus-visible:ring-primary"
            />
            <span className="text-xs text-text-muted">{t('explore.nameHint')}</span>
          </label>
        </div>
      </section>

      <section className="flex flex-col gap-3">
        <div className="flex items-baseline gap-2.5">
          <h2 className="text-sm font-semibold text-text-primary">{t('explore.panes.title')}</h2>
          {panes && panes.length > 0 && (
            <span className="font-mono text-xs text-text-muted">{panes.length}</span>
          )}
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-[repeat(auto-fit,minmax(320px,1fr))]">
          <article className="flex min-w-0 flex-col gap-3 rounded-lg border border-border bg-surface p-4 sm:col-span-2">
            <div className="flex flex-wrap items-start gap-2">
              <div className="min-w-0 flex-1">
                <h3 className="truncate text-sm font-semibold text-text-primary">{paneTitle}</h3>
                <p className="font-mono text-xs text-text-muted">{liveSummary}</p>
              </div>
              <div className="flex shrink-0 items-center gap-2">
                <Button
                  variant="outline"
                  size="sm"
                  icon={<Save className="size-3.5" />}
                  onClick={handleSave}
                  disabled={!canSave}
                >
                  {isEditing ? t('explore.panes.update') : t('explore.panes.save')}
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  icon={
                    activePane?.pinned ? (
                      <PinOff className="size-3.5" />
                    ) : (
                      <Pin className="size-3.5" />
                    )
                  }
                  onClick={handlePinCurrent}
                  disabled={!canPin}
                >
                  {activePane?.pinned ? t('explore.panes.unpin') : t('explore.panes.pin')}
                </Button>
              </div>
            </div>

            {chartConfig.viz !== 'map' && !isLoading && events.length === 0 ? (
              <EmptyState
                title={t('explore.emptyTitle')}
                description={t('explore.emptyDescription')}
              />
            ) : (
              <PaneChart
                config={chartConfig}
                color={color}
                scope={scopeId ? { type: scopeType, id: scopeId } : undefined}
                pageWindow={pageWindow}
                height={240}
              />
            )}
          </article>

          {isLoadingPanes ? (
            <p className="py-4 text-center text-sm text-text-muted sm:col-span-2">
              {t('explore.panes.loading')}
            </p>
          ) : !panes || panes.length === 0 ? (
            <button
              type="button"
              onClick={focusBuilder}
              className="rounded-lg border border-dashed border-border-strong p-7 text-center text-text-secondary transition-colors hover:border-primary hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary sm:col-span-2"
            >
              {t('explore.panes.empty')}
            </button>
          ) : (
            panes.map((pane) => (
              <SavedPaneCard
                key={pane.id}
                pane={pane}
                color={color}
                isActive={activePaneId === pane.id}
                pageWindow={pageWindow}
                pageRangeLabel={pageRangeLabel(pageRange)}
                onEdit={() => editPane(pane)}
                onPin={() => togglePin(pane)}
                onRemove={() => void removePane(pane)}
              />
            ))
          )}
        </div>
      </section>
    </div>
  );
};
