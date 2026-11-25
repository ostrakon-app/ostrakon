import { Pin, Save, Trash2 } from 'lucide-react';
import React, { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams, useSearchParams } from 'react-router-dom';
import { MetadataSchemaResponse, TriggerEvent } from '@/domain/entities/Event';
import {
  measureSumKey,
  sumMeasure,
  type Pane,
  type PaneConfig,
  type PaneInterval,
  type PaneRange,
  type PaneScopeType,
  type PaneViz,
} from '@/domain/entities/Pane';
import { pageRangeLabel, pageRangeWindow } from '@/domain/models/pageRange';
import { EmptyState } from '@/presentation/components/features/EmptyState';
import { KeyCombobox } from '@/presentation/components/features/explore/KeyCombobox';
import { PaneChart } from '@/presentation/components/features/PaneChart';
import { Button, toast } from '@/presentation/components/ui';
import { useConfirm } from '@/presentation/hooks/useConfirm';
import { usePageRange } from '@/presentation/hooks/usePageRange';
import {
  useCreatePane,
  useDeletePane,
  usePanes,
  useUpdatePane,
} from '@/presentation/hooks/usePanes';
import { TimeRange } from '@/shared/constants/config';
import {
  COUNTRY_DIMENSION,
  defaultVisualization,
  dimensionLabelKey,
  rankExploreKeys,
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
      ? 'border-primary bg-primary/10 text-primary-text'
      : 'border-border text-text-secondary hover:border-border-strong hover:text-text-primary'
  }`;

const ChipRow: React.FC<{ label: string; children: React.ReactNode }> = ({
  label,
  children,
}) => (
  <div className="flex flex-wrap items-center gap-1.5">
    <span className="w-[84px] shrink-0 text-xs uppercase tracking-wider text-text-secondary">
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
  // `sum:<key>` of the pane being built; null = count the events.
  const [measure, setMeasure] = useState<string | null>(null);
  // Explicit range of the pane being built; null = follow the page.
  const [rangeOverride, setRangeOverride] = useState<PaneRange | null>(null);
  const [visualization, setVisualization] = useState<ExploreVisualization>('bars');
  const [paneName, setPaneName] = useState('');
  const [activePaneId, setActivePaneId] = useState<string | null>(null);
  const [appliedConfig, setAppliedConfig] = useState<PaneConfig | null>(null);
  // The requested pane that could not be loaded (deleted, or no longer visible).
  const [paneUnavailable, setPaneUnavailable] = useState(false);
  const loadedPaneIdRef = useRef<string | null>(null);

  const { data: panes } = usePanes(scopeType, scopeId);
  const createPane = useCreatePane();
  const updatePane = useUpdatePane();
  const deletePane = useDeletePane();
  const { confirm } = useConfirm();
  const pageRange = usePageRange();
  const pageWindow = pageRangeWindow(pageRange);
  const activePane = panes?.find((pane) => pane.id === activePaneId) ?? null;
  // `?pane=<id>` puts the builder in edit mode on that pane, and stays in the
  // URL so a reload or a shared link keeps it.
  const requestedPaneId = searchParams.get('pane');

  const isCustomRange = timeRange === 'custom';
  const paneInterval: PaneInterval = isCustomRange ? '1h' : PANE_INTERVAL_BY_TIME_RANGE[timeRange];

  // Dimensions the applied pane uses stay selectable even when the metadata
  // schema no longer lists them.
  const extraDimensions = [appliedConfig?.dimension, appliedConfig?.cross].filter(
    (value): value is string => !!value && !baseDimensions.includes(value),
  );
  const dimensions = [...baseDimensions, ...extraDimensions];

  // Numeric keys can be summed; the applied pane's key stays selectable even when
  // the metadata schema no longer lists it.
  const sumKey = measureSumKey(measure ?? undefined);
  const numericKeys = Object.entries(metadataSchema?.fields ?? {})
    .filter(([, type]) => type === 'number')
    .map(([key]) => key)
    .sort();
  const sumKeys = sumKey && !numericKeys.includes(sumKey) ? [...numericKeys, sumKey] : numericKeys;

  const activeDimension = dimensions.includes(dimension) ? dimension : 'hour';
  const activeCross =
    cross && dimensions.includes(cross) && cross !== activeDimension ? cross : null;
  const rankedKeys = rankExploreKeys({
    fields: metadataSchema?.fields ?? {},
    stats: metadataSchema?.stats,
    totalEvents: metadataSchema?.totalEventsAnalyzed,
    extra: extraDimensions,
  });
  // A key serves one axis only. `@country` is never a breakdown: the map and its
  // sibling views are X-only.
  const showDisabled: Record<string, string> = activeCross
    ? { [activeCross]: t('explore.keys.usedAsCross') }
    : {};
  const crossDisabled: Record<string, string> = {
    [COUNTRY_DIMENSION]: t('explore.keys.noBreakdown'),
    [activeDimension]: t('explore.keys.usedAsShow'),
  };

  const builderViz = VISUALIZATION_TO_VIZ[visualization];
  const builderConfig: PaneConfig = {
    viz: builderViz,
    dimension: activeDimension,
    ...(activeCross ? { cross: activeCross } : {}),
    ...(measure ? { measure } : {}),
    ...(rangeOverride ? { range: rangeOverride } : {}),
    // Editing a pane keeps the filters the builder cannot express.
    ...(activePane?.config.filters ? { filters: activePane.config.filters } : {}),
    interval: paneInterval,
  };
  // A freshly applied pane keeps its full config (range, interval, cross,
  // filters) until the user edits the builder, so re-saving never rewrites it.
  const chartConfig = appliedConfig ?? builderConfig;

  // The Overview pencil links here with `?pane=<id>`: load that pane in the
  // builder once the list is in. An unknown pane drops the param and falls back
  // to a free exploration.
  useEffect(() => {
    if (!requestedPaneId || !panes || loadedPaneIdRef.current === requestedPaneId) return;
    loadedPaneIdRef.current = requestedPaneId;
    const requested = panes.find((pane) => pane.id === requestedPaneId);
    if (requested) {
      applyPane(requested);
      return;
    }
    setPaneUnavailable(true);
    const next = new URLSearchParams(searchParams);
    next.delete('pane');
    setSearchParams(next, { replace: true });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [requestedPaneId, panes]);

  const isEditing = activePane !== null;
  const isEditMode = !!requestedPaneId && isEditing;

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
      : sumKey
        ? t('explore.autoTitle.bySum', { key: sumKey, dimension: dimensionLabel(activeDimension) })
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

  // Back to the Overview: the tab and the edited pane leave the URL.
  const goToOverview = () => {
    const next = new URLSearchParams(searchParams);
    next.delete('pane');
    next.delete('tab');
    setSearchParams(next);
  };

  // Edit mode only: a free exploration is pinned, never saved on its own.
  const handleSave = () => {
    if (!activePane) return;
    updatePane.mutate(
      { id: activePane.id, data: { name: paneTitle, config: chartConfig } },
      {
        onSuccess: () => {
          toast.success(t('explore.panes.updateSuccess'));
          goToOverview();
        },
        onError: () => toast.error(t('explore.panes.updateError')),
      },
    );
  };

  const handleDelete = async () => {
    if (!activePane) return;
    const confirmed = await confirm({
      title: t('explore.panes.deleteTitle'),
      message: t('explore.panes.deleteMessage', { name: activePane.name }),
      confirmText: t('explore.panes.delete'),
      variant: 'danger',
    });
    if (!confirmed) return;
    deletePane.mutate(activePane.id, {
      onSuccess: () => {
        toast.success(t('explore.panes.deleteSuccess'));
        goToOverview();
      },
      onError: () => toast.error(t('explore.panes.deleteError')),
    });
  };

  const applyPane = (pane: Pane) => {
    setActivePaneId(pane.id);
    setAppliedConfig(pane.config);
    setDimension(pane.config.dimension);
    setCross(pane.config.cross ?? null);
    setMeasure(measureSumKey(pane.config.measure) ? (pane.config.measure ?? null) : null);
    setPaneName(pane.name);
    setVisualization(VIZ_TO_VISUALIZATION[pane.config.viz]);
    setRangeOverride(pane.config.range ?? null);
  };

  // A pane exists to be shown in the Overview: pinning creates it there, at the
  // end of the list, in one call.
  const handlePin = () => {
    if (!scopeId) return;
    createPane.mutate(
      {
        scopeType,
        scopeId,
        name: paneTitle,
        config: chartConfig,
      },
      {
        onSuccess: () => {
          toast.success(t('explore.panes.pinSuccess'));
          goToOverview();
        },
        onError: () => toast.error(t('explore.panes.pinError')),
      },
    );
  };

  // Editing a pane keeps it as the save target; a free exploration starts over.
  const resetApplied = () => {
    setAppliedConfig(null);
    if (isEditMode) return;
    setRangeOverride(null);
    setPaneName('');
    setActivePaneId(null);
  };

  const handleDimensionChange = (value: string) => {
    setDimension(value);
    const nextCross = cross === value ? null : cross;
    if (nextCross !== cross) setCross(nextCross);
    // `@country` proposes the map first. A map cannot follow another dimension,
    // and a cross-only viz cannot survive losing its cross: both fall back to
    // the default so the builder and the saved config agree with PaneChart.
    const lostCross = nextCross !== cross && CROSS_ONLY.includes(visualization);
    if (value === COUNTRY_DIMENSION && !nextCross && !sumKey) {
      setVisualization('map');
    } else if (visualization === 'map' || lostCross) {
      setVisualization(defaultVisualization(value, nextCross, !!sumKey));
    }
    resetApplied();
  };

  const handleCrossChange = (value: string | null) => {
    setCross(value);
    if (!visualizationsFor(activeDimension, value, !!sumKey).includes(visualization)) {
      setVisualization(defaultVisualization(activeDimension, value, !!sumKey));
    }
    resetApplied();
  };

  // A sum has no map: the geo endpoint only counts events.
  const handleMeasureChange = (key: string | null) => {
    setMeasure(key === null ? null : sumMeasure(key));
    if (!visualizationsFor(activeDimension, activeCross, key !== null).includes(visualization)) {
      setVisualization(defaultVisualization(activeDimension, activeCross, key !== null));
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

  const vizOptions = visualizationsFor(activeDimension, activeCross, !!sumKey);
  const canPin = !!scopeId && !createPane.isPending;

  return (
    <div className="flex flex-col gap-4">
      <section className="flex flex-col gap-3 rounded-lg border border-border bg-surface p-4">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h2 className="text-sm font-semibold text-text-primary">{t('explore.title')}</h2>
            <p className="text-xs text-text-secondary">
              {t('explore.subtitle')}
            </p>
          </div>
          {isEditMode && activePane && (
            <span className="rounded-full border border-primary bg-primary/10 px-2.5 py-1 text-xs text-primary-text">
              {t('explore.editing', { name: activePane.name })}
            </span>
          )}
        </div>

        {paneUnavailable && (
          <p role="status" className="text-xs text-text-secondary">
            {t('explore.paneUnavailable')}
          </p>
        )}

        <div className="flex flex-col gap-2">
          <ChipRow label={t('explore.show')}>
            <KeyCombobox
              keys={rankedKeys}
              value={activeDimension}
              onChange={(key) => key && handleDimensionChange(key)}
              label={t('explore.show')}
              keyLabel={dimensionLabel}
              disabled={showDisabled}
            />
          </ChipRow>

          <ChipRow label={t('explore.crossWith')}>
            <KeyCombobox
              keys={rankedKeys}
              value={activeCross}
              onChange={handleCrossChange}
              label={t('explore.crossWith')}
              keyLabel={dimensionLabel}
              disabled={crossDisabled}
              noneLabel={t('explore.crossNone')}
            />
          </ChipRow>

          {sumKeys.length > 0 && (
            <ChipRow label={t('explore.measure')}>
              <Chip active={!sumKey} onClick={() => handleMeasureChange(null)}>
                {t('explore.measureCount')}
              </Chip>
              {sumKeys.map((key) => (
                <Chip
                  key={key}
                  active={sumKey === key}
                  onClick={() => handleMeasureChange(key)}
                >
                  {t('explore.measureSum', { key })}
                </Chip>
              ))}
            </ChipRow>
          )}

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
            <span className="w-[84px] shrink-0 text-xs uppercase tracking-wider text-text-secondary">
              {t('explore.name')}
            </span>
            <input
              type="text"
              value={paneName}
              onChange={(event) => setPaneName(event.target.value)}
              placeholder={autoTitle}
              aria-label={t('explore.name')}
              maxLength={100}
              className="min-w-[180px] max-w-sm flex-1 rounded-md border border-border bg-background px-2.5 py-1.5 text-sm text-text-primary outline-none placeholder:text-text-secondary focus-visible:ring-2 focus-visible:ring-primary"
            />
            <span className="text-xs text-text-secondary">{t('explore.nameHint')}</span>
          </label>
        </div>
      </section>

      <article className="flex min-w-0 flex-col gap-3 rounded-lg border border-border bg-surface p-4">
        <div className="flex flex-wrap items-start gap-2">
          <div className="min-w-0 flex-1">
            <h3 className="truncate text-sm font-semibold text-text-primary">{paneTitle}</h3>
            <p className="font-mono text-xs text-text-secondary">{liveSummary}</p>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            {isEditMode && activePane ? (
              <>
                <Button variant="outline" size="sm" onClick={goToOverview}>
                  {t('common:actions.cancel')}
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  icon={<Trash2 className="size-3.5" />}
                  onClick={() => void handleDelete()}
                  disabled={deletePane.isPending}
                >
                  {t('explore.panes.delete')}
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  icon={<Save className="size-3.5" />}
                  onClick={handleSave}
                  disabled={updatePane.isPending}
                >
                  {t('explore.panes.update')}
                </Button>
              </>
            ) : (
              <Button
                variant="outline"
                size="sm"
                icon={<Pin className="size-3.5" />}
                onClick={handlePin}
                disabled={!canPin}
              >
                {t('explore.panes.pin')}
              </Button>
            )}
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
  </div>
);
};
