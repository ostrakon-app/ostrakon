import React, { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { TriggerEvent } from '@/domain/entities/Event';
import { PANE_RANGE_TO_FROM, type PaneConfig, type PaneScopeType } from '@/domain/entities/Pane';
import { GeoStatsMap } from '@/presentation/components/features/GeoStatsMap';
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
import {
  aggregateEvents,
  buildPunchcardRows,
  dimensionValue,
  type ExploreBucket,
  type ExploreLabels,
} from '@/presentation/pages/triggers/exploreData';

interface PaneChartProps {
  events: TriggerEvent[];
  config: PaneConfig;
  color?: string;
  height?: number;
  isLoading?: boolean;
  /** Trigger or group the pane belongs to; the map viz queries its geo endpoint. */
  scope?: { type: PaneScopeType; id: string };
}

const MAX_BARS = 12;
const MAX_DONUT_SLICES = 5;
const MAX_TABLE_ROWS = 15;
const MAX_HEATMAP_AXIS = 8;
const MAX_STACK_SERIES = 5;

// Builtin time dimensions keep their full natural axis (24 hours, 7 weekdays);
// only metadata dimensions are truncated to the most frequent values.
const limitAxis = (dimension: string, buckets: ExploreBucket[]): ExploreBucket[] =>
  dimension === 'hour' || dimension === 'weekday'
    ? buckets
    : buckets.slice(0, MAX_HEATMAP_AXIS);

/** Count events once per (row, column) pair so heatmaps and stacks stay O(events). */
const bucketPairCounts = (
  events: TriggerEvent[],
  rowDimension: string,
  columnDimension: string,
  labels: ExploreLabels,
): Map<string, number> => {
  const counts = new Map<string, number>();
  for (const event of events) {
    const row = dimensionValue(event, rowDimension, labels);
    const column = dimensionValue(event, columnDimension, labels);
    if (row === null || column === null) continue;
    const key = `${row}\u0000${column}`;
    counts.set(key, (counts.get(key) ?? 0) + 1);
  }
  return counts;
};

const pairKey = (row: string, column: string) => `${row}\u0000${column}`;

/**
 * Renders one Explore pane from raw events and its saved config. Shared by the
 * trigger Explore tab and the dashboard's pinned panes so both use the same
 * aggregation and F3 chart primitives.
 */
export const PaneChart: React.FC<PaneChartProps> = ({
  events,
  config,
  color = 'var(--color-primary)',
  height = 260,
  isLoading = false,
  scope,
}) => {
  const { t, i18n } = useTranslation('triggers');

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

  const buckets = useMemo(
    () => aggregateEvents(events, config.dimension, labels),
    [events, config.dimension, labels],
  );
  const total = buckets.reduce((sum, bucket) => sum + bucket.value, 0);

  const punchRows = useMemo(() => buildPunchcardRows(events, labels), [events, labels]);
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
    const rest = buckets
      .slice(MAX_DONUT_SLICES)
      .reduce((sum, bucket) => sum + bucket.value, 0);
    if (rest > 0) {
      top.push({
        label: t('explore.other'),
        value: rest,
        color: 'var(--color-text-muted)',
      });
    }
    return top;
  }, [buckets, t]);

  const tableRows = buckets.slice(0, MAX_TABLE_ROWS).map((bucket) => ({
    label: bucket.label,
    value: bucket.value,
    share: `${Math.round((bucket.value / Math.max(1, total)) * 100)}%`,
  }));

  const heatmap = useMemo(() => {
    if (!config.cross) return null;
    const columns = limitAxis(config.dimension, aggregateEvents(events, config.dimension, labels));
    const rows = limitAxis(config.cross, aggregateEvents(events, config.cross, labels));
    const counts = bucketPairCounts(events, config.cross, config.dimension, labels);
    const heatmapRows: HeatmapRow[] = rows.map((row) => ({
      label: row.label,
      cells: columns.map((column) => ({
        value: counts.get(pairKey(row.label, column.label)) ?? 0,
      })),
    }));
    return { columns: columns.map((column) => column.label), rows: heatmapRows };
  }, [events, config.cross, config.dimension, labels]);

  const stacked = useMemo(() => {
    if (!config.cross) return null;
    const allSeries = aggregateEvents(events, config.cross, labels);
    const topSeries = allSeries.slice(0, MAX_STACK_SERIES);
    const restSeries = allSeries.slice(MAX_STACK_SERIES);
    const counts = bucketPairCounts(events, config.dimension, config.cross, labels);

    const series: StackedSeries[] = topSeries.map((bucket, index) => ({
      key: `s${index}`,
      label: bucket.label,
      color: CHART_SERIES_COLORS[index % CHART_SERIES_COLORS.length],
    }));
    if (restSeries.length > 0) {
      series.push({
        key: 'other',
        label: t('explore.other'),
        color: 'var(--color-text-muted)',
      });
    }

    const data: StackedDatum[] = buckets.map((bucket) => {
      const row: StackedDatum = { label: bucket.label };
      topSeries.forEach((seriesBucket, index) => {
        row[`s${index}`] = counts.get(pairKey(bucket.label, seriesBucket.label)) ?? 0;
      });
      if (restSeries.length > 0) {
        row.other = restSeries.reduce(
          (sum, seriesBucket) =>
            sum + (counts.get(pairKey(bucket.label, seriesBucket.label)) ?? 0),
          0,
        );
      }
      return row;
    });

    return { series, data };
  }, [events, config.cross, config.dimension, buckets, labels, t]);

  // The map is fed by the geo endpoint, not by the raw events.
  if (config.viz === 'map') {
    return (
      <GeoStatsMap
        scopeType={scope?.type ?? 'trigger'}
        scopeId={scope?.id}
        params={{ from: PANE_RANGE_TO_FROM[config.range], filter: mapFilter }}
      />
    );
  }

  if (isLoading) {
    return <p className="py-10 text-center text-sm text-text-muted">{t('explore.loading')}</p>;
  }

  if (events.length === 0) {
    return <p className="py-10 text-center text-sm text-text-muted">{t('explore.noValues')}</p>;
  }

  if (config.viz !== 'punchcard' && buckets.length === 0) {
    return <p className="py-10 text-center text-sm text-text-muted">{t('explore.noValues')}</p>;
  }

  switch (config.viz) {
    case 'donut':
      return (
        <DonutChart
          data={donutData}
          centerValue={total.toLocaleString()}
          centerLabel={t('explore.events')}
          height={Math.min(height, 220)}
        />
      );
    case 'table':
      return (
        <ChartTable
          rows={tableRows}
          valueLabel={t('explore.table.value')}
          eventsLabel={t('explore.table.events')}
          shareLabel={t('explore.table.share')}
        />
      );
    case 'punchcard':
      return <Punchcard rows={punchRows} color={color} axisLabels={punchAxisLabels} />;
    case 'line':
      return <LineChart data={buckets} color={color} height={height} />;
    case 'heatmap':
      return heatmap ? (
        <Heatmap
          columns={heatmap.columns}
          rows={heatmap.rows}
          color={color}
          totalLabel={t('explore.table.events')}
        />
      ) : (
        <Bars data={buckets.slice(0, MAX_BARS)} color={color} height={height} />
      );
    case 'stack':
      return stacked ? (
        <StackedBars data={stacked.data} series={stacked.series} height={height} />
      ) : (
        <Bars data={buckets.slice(0, MAX_BARS)} color={color} height={height} />
      );
    case 'bars':
    case 'cols':
    default:
      return <Bars data={buckets.slice(0, MAX_BARS)} color={color} height={height} />;
  }
};
