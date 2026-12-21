import React, { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import {
  measureSumKey,
  resolvePaneWindow,
  type PaneConfig,
  type PaneScopeType,
  type PaneWindow,
} from '@/domain/entities/Pane';
import { GeoStatsMap } from '@/presentation/components/features/GeoStatsMap';
import { Badge } from '@/presentation/components/ui/Badge';
import {
  Bars,
  ChartTable,
  DonutChart,
  Heatmap,
  LineChart,
  Punchcard,
  StackedBars,
  type DonutDatum,
  type HeatmapRow,
  type StackedDatum,
  type StackedSeries,
} from '@/presentation/components/ui/charts';
import { CHART_SERIES_COLORS } from '@/presentation/components/ui/charts/chartTheme';
import { usePaneBreakdown, usePublicPaneBreakdown } from '@/presentation/hooks/usePanes';
import {
  bucketsFromBreakdown,
  buildPunchcardRows,
  gridFromBreakdown,
  pairKey,
  VISIBLE_VALUES,
  type ExploreBucket,
  type ExploreLabels,
} from '@/presentation/pages/triggers/exploreData';

interface PaneChartProps {
  config: PaneConfig;
  color?: string;
  height?: number;
  /** Trigger or group the pane reads: its exact figures come from the breakdown endpoint, the map from the geo one. */
  scope?: { type: PaneScopeType; id: string };
  /** Window of the page the pane sits on; used when the config has no range of its own. */
  pageWindow?: PaneWindow;
  /**
   * Where the figures come from. Absent: the signed-in endpoints, read through `scope`.
   * `public`: a public pane of a public trigger, read with no session
   * (`/public/panes/:id/data`, the map from `/public/triggers/:id/geo`).
   */
  source?: PaneChartPublicSource;
}

export interface PaneChartPublicSource {
  type: 'public';
  paneId: string;
  triggerId: string;
}

// The API resolves at most this many triggers of a scope (MaxScopeTriggers).
const MAX_SCOPE_TRIGGERS = 500;
const MAX_BARS = VISIBLE_VALUES.bars;
const MAX_DONUT_SLICES = VISIBLE_VALUES.donut;
const MAX_TABLE_ROWS = VISIBLE_VALUES.table;
const MAX_HEATMAP_AXIS = 8;
const MAX_STACK_SERIES = 5;

// Builtin time dimensions keep their full natural axis (24 hours, 7 weekdays);
// only metadata dimensions are truncated to the most frequent values.
const limitAxis = (dimension: string, buckets: ExploreBucket[]): ExploreBucket[] =>
  dimension === 'hour' || dimension === 'weekday'
    ? buckets
    : buckets.slice(0, MAX_HEATMAP_AXIS);

/**
 * Renders one Explore pane from its saved config. Shared by the Explore tab and
 * the dashboard's pinned panes: both read the same exact aggregation
 * (`GET /events/breakdown`, computed over the whole range) and draw it with the
 * same F3 chart primitives.
 */
export const PaneChart: React.FC<PaneChartProps> = ({
  config,
  color = 'var(--color-primary)',
  height = 260,
  scope,
  pageWindow,
  source,
}) => {
  const { t, i18n } = useTranslation('triggers');
  const isPublic = source?.type === 'public';
  // Only the hook of the active source fetches: the other one gets nothing to read.
  const authenticated = usePaneBreakdown(isPublic ? undefined : scope, config, pageWindow);
  const publicPane = usePublicPaneBreakdown(isPublic ? source.paneId : undefined, config, pageWindow);
  const { breakdown, isLoading } = isPublic ? publicPane : authenticated;
  // With a sum the figures are not whole numbers: format them, and name the measure.
  const sumKey = measureSumKey(config.measure);
  const formatValue = useMemo(() => {
    if (sumKey === null) return undefined;
    const format = new Intl.NumberFormat(i18n.language, { maximumFractionDigits: 4 });
    return (value: number) => format.format(value);
  }, [sumKey, i18n.language]);
  const figureLabel = sumKey === null ? t('explore.table.events') : t('explore.table.sum');

  const regionNames = useMemo(() => {
    try {
      return new Intl.DisplayNames([i18n.language], { type: 'region' });
    } catch {
      return null;
    }
  }, [i18n.language]);

  const labels = useMemo<ExploreLabels>(
    () => ({
      weekdays: [
        t('explore.weekdays.mon'),
        t('explore.weekdays.tue'),
        t('explore.weekdays.wed'),
        t('explore.weekdays.thu'),
        t('explore.weekdays.fri'),
        t('explore.weekdays.sat'),
        t('explore.weekdays.sun'),
      ],
      hour: (hour) => t('explore.hourLabel', { hour: String(hour).padStart(2, '0') }),
      // ISO code -> country name; an unknown code stays as is.
      country: (code) => {
        try {
          return regionNames?.of(code) ?? code;
        } catch {
          return code;
        }
      },
    }),
    [t, regionNames],
  );

  const mapFilter =
    config.filters && Object.keys(config.filters).length > 0
      ? JSON.stringify(config.filters)
      : undefined;

  const isCrossViz = !!config.cross && (config.viz === 'heatmap' || config.viz === 'stack');
  const hasCross = isCrossViz || config.viz === 'punchcard';

  const buckets = useMemo(
    () => (hasCross ? [] : bucketsFromBreakdown(breakdown?.buckets ?? [], config.dimension, labels)),
    [breakdown, hasCross, config.dimension, labels],
  );
  // Exact: the events (or the sum) the server counted, including the values beyond its limit.
  const total = (sumKey === null ? breakdown?.total : breakdown?.totalValue) ?? 0;

  const punchRows = useMemo(
    () =>
      config.viz === 'punchcard'
        ? buildPunchcardRows(breakdown?.pairs ?? [], labels, formatValue)
        : [],
    [config.viz, breakdown, labels, formatValue],
  );
  const punchAxisLabels = useMemo(
    () => [0, 6, 12, 18, 23].map((hour) => labels.hour(hour)),
    [labels],
  );

  const donutData = useMemo<DonutDatum[]>(() => {
    const top: DonutDatum[] = buckets.slice(0, MAX_DONUT_SLICES).map((bucket, index) => ({
      label: bucket.label,
      value: bucket.value,
      color: CHART_SERIES_COLORS[index % CHART_SERIES_COLORS.length],
    }));
    const shown = top.reduce((sum, slice) => sum + slice.value, 0);
    const rest = total - shown;
    if (rest > 1e-9) {
      top.push({
        label: t('explore.other'),
        value: rest,
        color: 'var(--color-text-secondary)',
      });
    }
    return top;
  }, [buckets, total, t]);

  const tableRows = buckets.slice(0, MAX_TABLE_ROWS).map((bucket) => ({
    label: bucket.label,
    value: bucket.value,
    share: `${total > 0 ? Math.round((bucket.value / total) * 100) : 0}%`,
  }));

  const grid = useMemo(
    () =>
      isCrossViz && config.cross
        ? gridFromBreakdown(breakdown?.pairs ?? [], config.dimension, config.cross, labels)
        : null,
    [isCrossViz, breakdown, config.dimension, config.cross, labels],
  );

  const heatmap = useMemo(() => {
    if (!grid || !config.cross) return null;
    const columns = limitAxis(config.dimension, grid.dimension);
    const rows = limitAxis(config.cross, grid.cross);
    const heatmapRows: HeatmapRow[] = rows.map((row) => ({
      label: row.label,
      cells: columns.map((column) => ({
        value: grid.counts.get(pairKey(column.label, row.label)) ?? 0,
      })),
    }));
    return { columns: columns.map((column) => column.label), rows: heatmapRows };
  }, [grid, config.cross, config.dimension]);

  const stacked = useMemo(() => {
    if (!grid) return null;
    const topSeries = grid.cross.slice(0, MAX_STACK_SERIES);
    const restSeries = grid.cross.slice(MAX_STACK_SERIES);
    const hasOther = restSeries.length > 0 || grid.otherByDimension.size > 0;

    const series: StackedSeries[] = topSeries.map((bucket, index) => ({
      key: `s${index}`,
      label: bucket.label,
      color: CHART_SERIES_COLORS[index % CHART_SERIES_COLORS.length],
    }));
    if (hasOther) {
      series.push({
        key: 'other',
        label: t('explore.other'),
        color: 'var(--color-text-secondary)',
      });
    }

    const data: StackedDatum[] = grid.dimension.map((bucket) => {
      const row: StackedDatum = { label: bucket.label };
      topSeries.forEach((seriesBucket, index) => {
        row[`s${index}`] = grid.counts.get(pairKey(bucket.label, seriesBucket.label)) ?? 0;
      });
      if (hasOther) {
        row.other =
          (grid.otherByDimension.get(bucket.label) ?? 0) +
          restSeries.reduce(
            (sum, seriesBucket) =>
              sum + (grid.counts.get(pairKey(bucket.label, seriesBucket.label)) ?? 0),
            0,
          );
      }
      return row;
    });

    return { series, data };
  }, [grid, t]);

  // The map is fed by the geo endpoint, not by the breakdown.
  if (config.viz === 'map') {
    return (
      <GeoStatsMap
        scopeType={scope?.type ?? 'trigger'}
        scopeId={isPublic ? source.triggerId : scope?.id}
        isPublic={isPublic}
        params={{ ...resolvePaneWindow(config, pageWindow), filter: mapFilter }}
      />
    );
  }

  if (isLoading) {
    return <p className="py-10 text-center text-sm text-text-secondary">{t('explore.loading')}</p>;
  }

  if (isPublic && !breakdown && publicPane.error) {
    const status = (publicPane.error as { status?: number }).status;
    return (
      <p role="status" className="py-10 text-center text-sm text-text-secondary">
        {status === 429
          ? t('explore.public.rateLimited')
          : status === 400
            ? t('explore.public.invalidWindow')
            : t('explore.public.error')}
      </p>
    );
  }

  const isEmpty = hasCross ? (breakdown?.pairs.length ?? 0) === 0 : buckets.length === 0;
  if (!breakdown || isEmpty) {
    return <p className="py-10 text-center text-sm text-text-secondary">{t('explore.noValues')}</p>;
  }

  const chart = ((): React.ReactNode => {
    switch (config.viz) {
      case 'donut':
        return (
          <DonutChart
            data={donutData}
            centerValue={formatValue ? formatValue(total) : total.toLocaleString()}
            centerLabel={sumKey === null ? t('explore.events') : t('explore.sumOf', { key: sumKey })}
            height={Math.min(height, 220)}
            formatValue={formatValue}
          />
        );
      case 'table':
        return (
          <ChartTable
            rows={tableRows}
            valueLabel={t('explore.table.value')}
            eventsLabel={figureLabel}
            shareLabel={t('explore.table.share')}
            formatValue={formatValue}
          />
        );
      case 'punchcard':
        return <Punchcard rows={punchRows} color={color} axisLabels={punchAxisLabels} />;
      case 'line':
        return <LineChart data={buckets} color={color} height={height} formatValue={formatValue} />;
      case 'heatmap':
        return heatmap ? (
          <Heatmap
            columns={heatmap.columns}
            rows={heatmap.rows}
            color={color}
            totalLabel={figureLabel}
            formatValue={formatValue}
          />
        ) : (
          <Bars data={buckets.slice(0, MAX_BARS)} color={color} height={height} formatValue={formatValue} />
        );
      case 'stack':
        return stacked ? (
          <StackedBars
            data={stacked.data}
            series={stacked.series}
            height={height}
            formatValue={formatValue}
          />
        ) : (
          <Bars data={buckets.slice(0, MAX_BARS)} color={color} height={height} formatValue={formatValue} />
        );
      case 'bars':
      case 'cols':
      default:
        return (
          <Bars data={buckets.slice(0, MAX_BARS)} color={color} height={height} formatValue={formatValue} />
        );
    }
  })();

  if (!breakdown.truncated) return <>{chart}</>;

  return (
    <div className="flex flex-col gap-2">
      <div className="flex justify-end">
        <Badge variant="warning" title={t('explore.partial.tooltip', { max: MAX_SCOPE_TRIGGERS })}>
          {t('explore.partial.badge')}
        </Badge>
      </div>
      {chart}
    </div>
  );
};
