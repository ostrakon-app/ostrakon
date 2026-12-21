import { ArrowLeft, Pin, Save, Trash2 } from 'lucide-react';
import React, { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams, useSearchParams } from 'react-router-dom';
import { MetadataSchemaResponse, TriggerEvent } from '@/domain/entities/Event';
import {
  measureSumKey,
  publicPaneBlockedKey,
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
  dimensionLabelKey,
  isTimeDimension,
  rankExploreKeys,
  unavailableReasons,
  visualizationsFor,
  VISIBLE_VALUES,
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

/** Old panes the builder no longer offers: kept as they are until the user changes them. */
type LegacyKind = 'line' | 'punchcard';

interface Template {
  id: string;
  title: string;
  sub: string;
  dimension: string;
  cross: string | null;
  measure: string | null;
  visualization: ExploreVisualization;
}

const TemplateCard: React.FC<{ template: Template; onPick: (template: Template) => void }> = ({
  template,
  onPick,
}) => (
  <button
    type="button"
    onClick={() => onPick(template)}
    className="flex min-w-[160px] shrink-0 flex-col items-start gap-0.5 rounded-lg border border-border bg-surface-elevated px-3 py-2 text-left outline-none transition-colors hover:border-border-strong focus-visible:ring-2 focus-visible:ring-primary"
  >
    <span className="text-sm font-medium text-text-primary">{template.title}</span>
    <span className="font-mono text-xs text-text-secondary">{template.sub}</span>
  </button>
);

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
  /** The trigger is public and the account can manage it: an edited pane can be published. */
  canMakePublic?: boolean;
}

export const TriggerExploreTab: React.FC<TriggerExploreTabProps> = ({
  events,
  metadataSchema,
  color,
  isLoading,
  timeRange,
  scope,
  canMakePublic = false,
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
  // The name follows the sentence until the user types one.
  const [nameEdited, setNameEdited] = useState(false);
  const [breakdownOpen, setBreakdownOpen] = useState(false);
  const [legacy, setLegacy] = useState<LegacyKind | null>(null);
  const [activePaneId, setActivePaneId] = useState<string | null>(null);
  const [appliedConfig, setAppliedConfig] = useState<PaneConfig | null>(null);
  // The "Show on the public page" choice of the pane being edited.
  const [isPublic, setIsPublic] = useState(false);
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

  const cardinalityOf = (key: string) => {
    const found = rankedKeys.find((candidate) => candidate.key === key);
    return { distinct: found?.distinct, distinctCapped: found?.distinctCapped };
  };
  const sampleSize = metadataSchema?.totalEventsAnalyzed || undefined;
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
  // A key visitors cannot read keeps the pane private (the API refuses it too).
  const publicBlockedKey = publicPaneBlockedKey(chartConfig);
  const showPublicOption = canMakePublic && scopeType === 'trigger' && isEditMode;
  // A public pane can always be made private (the API asks no manage right for it),
  // even when publishing is not offered any more: the box then only unchecks.
  const unpublishOnly = !showPublicOption && isEditMode && !!activePane?.public;
  const showPublicControl = showPublicOption || unpublishOnly;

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

  const paneTitle = (nameEdited && paneName.trim()) || autoTitle;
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
    const makePublic = isPublic && publicBlockedKey === null;
    updatePane.mutate(
      {
        id: activePane.id,
        data: {
          name: paneTitle,
          config: chartConfig,
          ...(showPublicOption || (unpublishOnly && !makePublic) ? { public: makePublic } : {}),
        },
      },
      {
        onSuccess: () => {
          // A public pane saved private only because its config is now blocked.
          toast.success(
            activePane.public && isPublic && publicBlockedKey !== null
              ? t('explore.panes.updateMadePrivate', { key: publicBlockedKey })
              : t('explore.panes.updateSuccess'),
          );
          goToOverview();
        },
        onError: (error) => {
          const status = (error as { status?: number }).status;
          toast.error(
            status === 403
              ? t('explore.panes.updateForbidden')
              : status === 400 && makePublic
                ? t('explore.panes.updateInvalidPublic')
                : t('explore.panes.updateError'),
          );
        },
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
    // The builder no longer draws a punch card: it opens as the heatmap it is
    // (Weekday then Hour of day), and saving converts it.
    const isPunch = pane.config.viz === 'punchcard';
    const config: PaneConfig = isPunch
      ? { ...pane.config, viz: 'heatmap', dimension: 'weekday', cross: 'hour' }
      : pane.config;
    setActivePaneId(pane.id);
    setAppliedConfig(config);
    setDimension(config.dimension);
    setCross(config.cross ?? null);
    setBreakdownOpen(!!config.cross);
    setMeasure(measureSumKey(config.measure) ? (config.measure ?? null) : null);
    setPaneName(pane.name);
    setIsPublic(pane.public);
    setNameEdited(true);
    setVisualization(VIZ_TO_VISUALIZATION[config.viz]);
    setRangeOverride(config.range ?? null);
    const isLegacyLine =
      config.viz === 'line' && (!!config.cross || !isTimeDimension(config.dimension));
    setLegacy(isPunch ? 'punchcard' : isLegacyLine ? 'line' : null);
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

  // The builder now differs from the pane it was loaded from: the pane stays the
  // save target, but its stored config is no longer what the preview shows.
  const resetApplied = () => {
    setAppliedConfig(null);
    setLegacy(null);
  };

  // A change of key, breakdown or measure keeps the view only when it is still
  // valid: a legacy Line leaves Line, `@country` proposes the map first.
  const reconfigure = (next: {
    dimension?: string;
    cross?: string | null;
    measure?: string | null;
  }) => {
    const nextDimension = next.dimension ?? activeDimension;
    const nextCross = next.cross === undefined ? activeCross : next.cross;
    const nextMeasure = next.measure === undefined ? measure : next.measure;
    const summed = !!measureSumKey(nextMeasure ?? undefined);
    const options = visualizationsFor(nextDimension, nextCross, summed, cardinalityOf(nextDimension));
    if (next.dimension !== undefined) setDimension(nextDimension);
    if (next.cross !== undefined) setCross(nextCross);
    if (next.measure !== undefined) setMeasure(nextMeasure);
    if (
      next.dimension === COUNTRY_DIMENSION &&
      !nextCross &&
      !summed
    ) {
      setVisualization('map');
    } else if (legacy === 'line' || !options.includes(visualization)) {
      setVisualization(options[0]);
    }
    resetApplied();
  };

  const handleDimensionChange = (value: string) => reconfigure({ dimension: value });

  const handleCrossChange = (value: string | null) => {
    if (value === null) setBreakdownOpen(false);
    reconfigure({ cross: value });
  };

  // A sum has no map: the geo endpoint only counts events.
  const handleMeasureChange = (key: string | null) =>
    reconfigure({ measure: key === null ? null : sumMeasure(key) });

  const applyTemplate = (template: Template) => {
    setDimension(template.dimension);
    setCross(template.cross);
    setBreakdownOpen(!!template.cross);
    setMeasure(template.measure);
    setVisualization(template.visualization);
    setRangeOverride(null);
    setNameEdited(false);
    resetApplied();
  };

  // The range is the one setting an existing pane keeps editing in place: the
  // applied config follows, so Update pane saves it (back to the page included).
  const handleRangeChange = (value: PaneRange | null) => {
    setRangeOverride(value);
    if (appliedConfig) setAppliedConfig({ ...appliedConfig, range: value ?? undefined });
  };

  const handleVisualizationChange = (value: ExploreVisualization) => {
    // Picking the view already shown changes nothing: a legacy Line keeps its badge and notice.
    if (value === visualization) return;
    setVisualization(value);
    resetApplied();
  };

  const cardinality = cardinalityOf(activeDimension);
  const vizOptions = visualizationsFor(activeDimension, activeCross, !!sumKey, cardinality);
  // A legacy Line stays offered (and selected) until something changes.
  const shownVizOptions =
    legacy === 'line' && !vizOptions.includes('line') ? [...vizOptions, 'line' as const] : vizOptions;
  const reasons = unavailableReasons(activeDimension, activeCross, !!sumKey, cardinality);

  const attributeKeys = rankedKeys.filter(
    (key) => key.group === 'attribute' && key.key !== COUNTRY_DIMENSION,
  );
  const topAttribute = attributeKeys[0]?.key;
  const firstNumber = rankedKeys.find((key) => key.group === 'number')?.key;
  const templates: Template[] = [
    {
      id: 'activityByHour',
      title: t('explore.templates.activityByHour'),
      sub: t('explore.templates.activityByHourSub'),
      dimension: 'hour',
      cross: null,
      measure: null,
      visualization: 'bars',
    },
    {
      id: 'typicalWeek',
      title: t('explore.templates.typicalWeek'),
      sub: t('explore.templates.typicalWeekSub'),
      dimension: 'weekday',
      cross: 'hour',
      measure: null,
      visualization: 'heatmap',
    },
    {
      id: 'countries',
      title: t('explore.templates.countries'),
      sub: t('explore.templates.countriesSub'),
      dimension: COUNTRY_DIMENSION,
      cross: null,
      measure: null,
      visualization: 'map',
    },
    ...(topAttribute
      ? [
          {
            id: 'top',
            title: t('explore.templates.top', { key: topAttribute }),
            sub: t('explore.templates.topSub', { key: topAttribute }),
            dimension: topAttribute,
            cross: null,
            measure: null,
            visualization: 'bars' as const,
          },
        ]
      : []),
    ...(topAttribute && firstNumber
      ? [
          {
            id: 'sumBy',
            title: t('explore.templates.sumBy', { key: firstNumber, dimension: topAttribute }),
            sub: t('explore.templates.sumBySub', { dimension: topAttribute }),
            dimension: topAttribute,
            cross: null,
            measure: sumMeasure(firstNumber),
            visualization: 'bars' as const,
          },
        ]
      : []),
  ];

  // "Top N of M": the views that draw a limited number of values, on a key whose
  // value count the sample says is larger. Time keys are drawn whole.
  const previewKey = chartConfig.cross || isTimeDimension(chartConfig.dimension) ? null : chartConfig.dimension;
  const previewLimit =
    chartConfig.viz === 'bars' || chartConfig.viz === 'cols'
      ? VISIBLE_VALUES.bars
      : chartConfig.viz === 'table'
        ? VISIBLE_VALUES.table
        : chartConfig.viz === 'donut'
          ? VISIBLE_VALUES.donut
          : null;
  const previewCardinality = previewKey ? cardinalityOf(previewKey) : null;
  const truncated =
    previewLimit !== null &&
    previewCardinality?.distinct !== undefined &&
    previewCardinality.distinct > previewLimit;
  const canPin = !!scopeId && !createPane.isPending;

  const filterEntries = Object.entries(activePane?.config.filters ?? {});
  const filterSummary = filterEntries.map(([key, value]) => `${key}=${String(value)}`).join(', ');
  const notice =
    legacy === 'line'
      ? t('explore.legacy.line')
      : legacy === 'punchcard'
        ? t('explore.legacy.punchcard')
        : null;
  const showBreakdown = breakdownOpen || !!activeCross;

  return (
    <div className="flex flex-col gap-4">
      {isEditMode && activePane && (
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="rounded-full border border-primary bg-primary/10 px-2.5 py-1 text-xs text-primary-text">
            {t('explore.editing', { name: activePane.name })}
          </span>
          <button
            type="button"
            onClick={goToOverview}
            className="inline-flex items-center gap-1.5 rounded-sm text-xs text-text-secondary outline-none hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary"
          >
            <ArrowLeft aria-hidden="true" className="size-3.5" />
            {t('explore.backToOverview')}
          </button>
        </div>
      )}

      {paneUnavailable && (
        <p role="status" className="text-xs text-text-secondary">
          {t('explore.paneUnavailable')}
        </p>
      )}

      {!isEditMode && (
        <section className="flex flex-col gap-2">
          <h2 className="text-xs uppercase tracking-widest text-text-secondary">
            {t('explore.templates.title')}
          </h2>
          <div className="flex gap-2 overflow-x-auto pb-1">
            {templates.map((template) => (
              <TemplateCard key={template.id} template={template} onPick={applyTemplate} />
            ))}
          </div>
        </section>
      )}

      <div className="grid items-start gap-4 lg:grid-cols-2">
        <section className="order-2 flex min-w-0 flex-col gap-3 rounded-lg border border-border bg-surface p-4 lg:order-1">
          <div>
            <h2 className="text-sm font-semibold text-text-primary">{t('explore.title')}</h2>
            <p className="text-xs text-text-secondary">{t('explore.subtitle')}</p>
          </div>

          <div className="flex flex-col gap-2">
            <ChipRow label={t('explore.sentence.count')}>
              <Chip active={!sumKey} onClick={() => handleMeasureChange(null)}>
                {t('explore.measureCount')}
              </Chip>
              {sumKeys.map((key) => (
                <Chip key={key} active={sumKey === key} onClick={() => handleMeasureChange(key)}>
                  {t('explore.measureSum', { key })}
                </Chip>
              ))}
            </ChipRow>

            <ChipRow label={t('explore.sentence.by')}>
              <KeyCombobox
                keys={rankedKeys}
                value={activeDimension}
                onChange={(key) => key && handleDimensionChange(key)}
                label={t('explore.show')}
                keyLabel={dimensionLabel}
                disabled={showDisabled}
                sampleSize={sampleSize}
              />
            </ChipRow>

            <ChipRow label={t('explore.sentence.thenBy')}>
              {showBreakdown ? (
                <KeyCombobox
                  keys={rankedKeys}
                  value={activeCross}
                  onChange={handleCrossChange}
                  label={t('explore.crossWith')}
                  keyLabel={dimensionLabel}
                  disabled={crossDisabled}
                  noneLabel={t('explore.crossNone')}
                  sampleSize={sampleSize}
                />
              ) : (
                <Chip active={false} onClick={() => setBreakdownOpen(true)}>
                  {t('explore.sentence.addBreakdown')}
                </Chip>
              )}
            </ChipRow>

            <ChipRow label={t('explore.sentence.over')}>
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

            <ChipRow label={t('explore.sentence.as')}>
              {shownVizOptions.map((value) => (
                <Chip
                  key={value}
                  active={visualization === value}
                  onClick={() => handleVisualizationChange(value)}
                >
                  {t(`explore.visualizations.${value}`)}
                  {legacy === 'line' && value === 'line' && (
                    <span className="ml-1.5 rounded-sm border border-border px-1 text-xs text-text-secondary">
                      {t('explore.legacy.badge')}
                    </span>
                  )}
                </Chip>
              ))}
            </ChipRow>
            <ul className="flex flex-col gap-0.5 pl-[90px] text-xs text-text-secondary">
              {reasons.map((reason) => (
                <li key={reason}>{t(`explore.reasons.${reason}`)}</li>
              ))}
            </ul>

            {notice && (
              <p
                role="note"
                className="rounded-md border border-border bg-surface-elevated px-3 py-2 text-xs text-text-secondary"
              >
                {notice}
              </p>
            )}

            {filterEntries.length > 0 && (
              <p className="text-xs text-text-secondary">
                <span className="font-mono">
                  {t('explore.filtersKept', { count: filterEntries.length, filters: filterSummary })}
                </span>
                <br />
                {t('explore.filtersNote')}
              </p>
            )}

            <label className="flex flex-wrap items-center gap-1.5">
              <span className="w-[84px] shrink-0 text-xs uppercase tracking-wider text-text-secondary">
                {t('explore.name')}
              </span>
              <input
                type="text"
                value={nameEdited ? paneName : autoTitle}
                onChange={(event) => {
                  setPaneName(event.target.value);
                  setNameEdited(true);
                }}
                placeholder={autoTitle}
                aria-label={t('explore.name')}
                maxLength={100}
                className="min-w-[180px] max-w-sm flex-1 rounded-md border border-border bg-background px-2.5 py-1.5 text-sm text-text-primary outline-none placeholder:text-text-secondary focus-visible:ring-2 focus-visible:ring-primary"
              />
              {nameEdited && paneName.trim() !== autoTitle && (
                <button
                  type="button"
                  onClick={() => setNameEdited(false)}
                  className="rounded-sm text-xs text-text-secondary underline outline-none hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary"
                >
                  {t('explore.nameAuto')}
                </button>
              )}
            </label>

            {showPublicControl && (
              <div className="flex flex-col gap-1">
                <label className="flex items-center gap-2 text-sm text-text-primary">
                  <input
                    type="checkbox"
                    checked={isPublic && publicBlockedKey === null}
                    disabled={publicBlockedKey !== null || (unpublishOnly && !isPublic)}
                    onChange={(event) => setIsPublic(event.target.checked)}
                    className="size-4 accent-primary"
                  />
                  {t('explore.panes.public.label')}
                </label>
                {publicBlockedKey !== null && (
                  <p className="text-xs text-warning">
                    {t('explore.panes.public.blocked', { key: publicBlockedKey })}
                  </p>
                )}
                <p className="text-xs text-text-secondary">
                  {unpublishOnly ? t('explore.panes.public.unpublishOnly') : t('explore.panes.public.note')}
                </p>
              </div>
            )}
          </div>
        </section>

        <article className="order-1 flex min-w-0 flex-col gap-3 rounded-lg border border-border bg-surface p-4 lg:sticky lg:top-4 lg:order-2">
          <div className="flex flex-wrap items-start gap-2">
            <div className="min-w-0 flex-1">
              <h3 className="truncate text-sm font-semibold text-text-primary">{paneTitle}</h3>
              <p className="font-mono text-xs text-text-secondary">{liveSummary}</p>
            </div>
            <div className="flex shrink-0 items-center gap-2">
              {isEditMode && activePane ? (
                <>
                  <Button
                    variant="danger"
                    size="sm"
                    icon={<Trash2 className="size-3.5" />}
                    onClick={() => void handleDelete()}
                    disabled={deletePane.isPending}
                  >
                    {t('explore.panes.delete')}
                  </Button>
                  <Button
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

          {truncated && previewLimit !== null && previewCardinality?.distinct !== undefined && (
            <p className="text-xs text-text-secondary">
              {t(
                previewCardinality.distinctCapped ? 'explore.preview.topOfMore' : 'explore.preview.topOf',
                { shown: previewLimit, total: previewCardinality.distinct },
              )}
            </p>
          )}
        </article>
      </div>
    </div>
  );
};
