import React, { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { MetadataSchemaResponse, TriggerEvent } from '@/domain/entities/Event';
import { EmptyState } from '@/presentation/components/features/EmptyState';
import { Bars, ChartTable, DonutChart, Punchcard, type DonutDatum } from '@/presentation/components/ui/charts';
import { CHART_SERIES_COLORS } from '@/presentation/components/ui/charts/chartTheme';
import { aggregateEvents, buildPunchcardRows, type ExploreLabels } from './exploreData';

type ExploreVisualization = 'bars' | 'donut' | 'punch' | 'table';

const VISUALIZATIONS: ExploreVisualization[] = ['bars', 'donut', 'punch', 'table'];

interface TriggerExploreTabProps {
  events: TriggerEvent[];
  metadataSchema?: MetadataSchemaResponse;
  color: string;
  isLoading: boolean;
}

export const TriggerExploreTab: React.FC<TriggerExploreTabProps> = ({
  events,
  metadataSchema,
  color,
  isLoading,
}) => {
  const { t } = useTranslation('triggers');
  const metadataKeys = Object.keys(metadataSchema?.fields ?? {}).sort();
  const dimensions = ['hour', 'weekday', ...metadataKeys];

  const [dimension, setDimension] = useState('hour');
  const [visualization, setVisualization] = useState<ExploreVisualization>('bars');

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
    }),
    [t],
  );

  const activeDimension = dimensions.includes(dimension) ? dimension : 'hour';
  const buckets = useMemo(
    () => aggregateEvents(events, activeDimension, labels),
    [events, activeDimension, labels],
  );
  const punchRows = useMemo(() => buildPunchcardRows(events, labels), [events, labels]);
  const punchAxisLabels = useMemo(
    () => [0, 6, 12, 18, 23].map((hour) => labels.hour(hour)),
    [labels],
  );

  const total = buckets.reduce((sum, bucket) => sum + bucket.value, 0);

  const donutData = useMemo<DonutDatum[]>(() => {
    const top: DonutDatum[] = buckets.slice(0, 5).map((bucket, index) => ({
      label: bucket.label,
      value: bucket.value,
      color: CHART_SERIES_COLORS[index % CHART_SERIES_COLORS.length],
    }));
    const rest = buckets.slice(5).reduce((sum, bucket) => sum + bucket.value, 0);
    if (rest > 0) {
      top.push({
        label: t('explore.other'),
        value: rest,
        color: 'var(--color-text-muted)',
      });
    }
    return top;
  }, [buckets, t]);

  const tableRows = buckets.slice(0, 15).map((bucket) => ({
    label: bucket.label,
    value: bucket.value,
    share: `${Math.round((bucket.value / Math.max(1, total)) * 100)}%`,
  }));

  if (!isLoading && events.length === 0) {
    return (
      <EmptyState
        title={t('explore.emptyTitle')}
        description={t('explore.emptyDescription')}
      />
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-3 rounded-xl border border-border bg-surface p-4 sm:flex-row sm:items-end sm:justify-between">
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
                onChange={(event) => setDimension(event.target.value)}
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
              onChange={(event) => setVisualization(event.target.value as ExploreVisualization)}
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

      <div className="rounded-xl border border-border bg-surface p-4">
        {isLoading ? (
          <p className="py-10 text-center text-sm text-text-muted">{t('explore.loading')}</p>
        ) : visualization !== 'punch' && buckets.length === 0 ? (
          <p className="py-10 text-center text-sm text-text-muted">{t('explore.noValues')}</p>
        ) : visualization === 'bars' ? (
          <Bars data={buckets.slice(0, 12)} color={color} height={260} />
        ) : visualization === 'donut' ? (
          <DonutChart
            data={donutData}
            centerValue={total.toLocaleString()}
            centerLabel={t('explore.events')}
            height={220}
          />
        ) : visualization === 'punch' ? (
          <Punchcard
            rows={punchRows}
            color={color}
            axisLabels={punchAxisLabels}
          />
        ) : (
          <ChartTable
            rows={tableRows}
            valueLabel={t('explore.table.value')}
            eventsLabel={t('explore.table.events')}
            shareLabel={t('explore.table.share')}
          />
        )}
      </div>
    </div>
  );
};
