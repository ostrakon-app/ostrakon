import type { TFunction } from 'i18next';
import { ChevronDown, ChevronRight, Folder, FolderPlus, Plus, Zap } from 'lucide-react';
import React, { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import {
  Button,
  ChartTypeToggle,
  ErrorState,
  KpiCard,
  Skeleton,
  SparklineCell,
  StackedBars,
} from '@/presentation/components/ui';
import { TriggerEvent } from '../../../domain/entities/SSEEvent';
import { TriggerWithStats } from '../../../domain/entities/Trigger';
import { DashboardGroupRow } from '../../../domain/models/dashboardModel';
import {
  GROUP_ICONS,
  StatsInterval,
  TIME_RANGES,
  TimeRange,
} from '../../../shared/constants/config';
import { CreateGroupModal } from '../../components/features/CreateGroupModal';
import { TriggerOwnerBadge } from '../../components/features/TriggerOwnerBadge';
import { useCreateTriggerModal } from '../../hooks';
import { useDashboardViewModel } from '../../viewModels/useDashboardViewModel';

type DashboardView = 'overview' | 'wall';

const VIEWS: { value: DashboardView; labelKey: string }[] = [
  { value: 'overview', labelKey: 'views.overview' },
  { value: 'wall', labelKey: 'views.wall' },
];

const FLASH_MS = 700;

// Chart bar heights and table row widths for the loading skeleton, so it
// mirrors the real layout instead of collapsing into two grey blocks.
const SKELETON_BAR_HEIGHTS = [
  38, 62, 45, 78, 52, 34, 70, 58, 42, 84, 48, 66,
  30, 74, 56, 40, 80, 50, 64, 36, 72, 46, 60, 44,
];
const SKELETON_ROW_WIDTHS = ['w-2/3', 'w-1/2', 'w-3/5', 'w-2/5'];

const CONTROL_CLASS =
  'cursor-pointer rounded-md border border-border bg-background px-2 py-1 font-mono text-xs text-text-primary outline-none transition-colors hover:border-border-hover focus-visible:ring-2 focus-visible:ring-primary';

const iconForGroup = (icon: string | null): React.ReactNode =>
  GROUP_ICONS.find((entry) => entry.value === icon)?.icon ?? <Folder className="size-4" />;

// Account-owned triggers are the default, so only surface a badge when the
// owner is something else (organization or system).
const hasNonAccountOwner = (trigger: TriggerWithStats): boolean =>
  trigger.ownerType === 'tenant' || trigger.ownerType === 'system';

function formatClock(iso: string, locale: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit' }).format(date);
}

function formatLastSeen(iso: string | null, t: TFunction, locale: string): string {
  if (!iso) return t('table.noLast');
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return t('table.noLast');

  const minutes = Math.floor((Date.now() - date.getTime()) / 60_000);
  if (minutes < 1) return t('table.justNow');
  if (minutes < 60) return t('table.minutesAgo', { value: minutes });

  const hours = Math.floor(minutes / 60);
  if (hours < 24) return t('table.hoursAgo', { value: hours });

  return formatClock(iso, locale);
}

function summarizeMetadata(metadata: Record<string, unknown>): string {
  const entries = Object.entries(metadata ?? {})
    .filter(([key]) => !key.startsWith('_'))
    .slice(0, 2);
  return entries.map(([key, value]) => `${key}: ${String(value)}`).join(' · ');
}

interface FlashValueProps {
  value: number;
  className?: string;
  defaultColorClass: string;
}

/** All-time counter that flashes success while a new event lands. */
const FlashValue: React.FC<FlashValueProps> = ({ value, className = '', defaultColorClass }) => {
  const [previous, setPrevious] = useState(value);
  const [flash, setFlash] = useState(false);

  // Adjusting state during render is React's documented pattern for deriving
  // state from props: no extra commit, and the first render never flashes.
  if (value !== previous) {
    setPrevious(value);
    setFlash(value > previous);
  }

  useEffect(() => {
    if (!flash) return undefined;
    const timeout = setTimeout(() => setFlash(false), FLASH_MS);
    return () => clearTimeout(timeout);
  }, [flash]);

  return (
    <span
      className={`${className} transition-colors ${flash ? 'text-success' : defaultColorClass}`}
    >
      {value.toLocaleString()}
    </span>
  );
};

interface LiveStreamProps {
  events: TriggerEvent[];
  triggers: TriggerWithStats[];
  onOpenExplorer: () => void;
  onOpenTrigger: (triggerId: string) => void;
}

const LiveStream: React.FC<LiveStreamProps> = ({ events, triggers, onOpenExplorer, onOpenTrigger }) => {
  const { t, i18n } = useTranslation('dashboard');

  const triggerById = useMemo(
    () => new Map(triggers.map((trigger) => [trigger.id, trigger])),
    [triggers],
  );

  return (
    <section className="flex flex-col rounded-lg border border-border bg-surface min-w-0">
      <div className="flex items-center gap-2 px-4 pt-3.5 pb-2.5">
        <span className="size-1.5 rounded-full bg-accent-live" />
        <span className="flex-1 font-semibold text-text-primary">{t('stream.title')}</span>
        <button
          type="button"
          onClick={onOpenExplorer}
          className="rounded text-xs text-primary transition-colors hover:text-primary-hover focus-visible:ring-2 focus-visible:ring-primary"
        >
          {t('stream.openExplorer')} →
        </button>
      </div>
      <div className="flex flex-col">
        {events.length === 0 ? (
          <p className="px-4 py-6 text-center text-sm text-text-muted">{t('stream.empty')}</p>
        ) : (
          events.slice(0, 8).map((event, index) => {
            const trigger = triggerById.get(event.triggerId);
            return (
              <button
                type="button"
                key={`${event.eventTime}-${index}`}
                onClick={() => onOpenTrigger(event.triggerId)}
                className="flex items-center gap-2.5 border-t border-border px-4 py-1.5 text-left outline-none transition-colors hover:bg-surface-hover focus-visible:ring-2 focus-visible:ring-primary"
              >
                <span className="shrink-0 font-mono text-xs text-text-muted tabular-nums">
                  {formatClock(event.eventTime, i18n.language)}
                </span>
                <span
                  className="size-1.5 shrink-0 rounded-sm"
                  style={{ backgroundColor: trigger?.strokeColor || 'var(--color-primary)' }}
                />
                <span className="shrink-0 font-medium text-text-primary">{trigger?.name ?? event.triggerId}</span>
                <span className="flex-1 min-w-0 overflow-hidden text-ellipsis whitespace-nowrap text-right font-mono text-xs text-text-secondary">
                  {summarizeMetadata(event.metadata)}
                </span>
              </button>
            );
          })
        )}
      </div>
    </section>
  );
};

interface OverviewTableProps {
  rows: DashboardGroupRow[];
  collapsed: Set<string>;
  onToggleGroup: (key: string) => void;
  onFire: (trigger: TriggerWithStats) => void;
  onOpenTrigger: (triggerId: string) => void;
  onOpenGroup: (groupId: string) => void;
}

const OverviewTable: React.FC<OverviewTableProps> = ({
  rows,
  collapsed,
  onToggleGroup,
  onFire,
  onOpenTrigger,
  onOpenGroup,
}) => {
  const { t, i18n } = useTranslation('dashboard');
  const gridCols = 'grid grid-cols-[minmax(0,1.6fr)_90px_80px_100px_70px_70px] items-center gap-3';

  return (
    <section className="overflow-x-auto rounded-lg border border-border bg-surface">
      <div className="min-w-[640px]">
        <div className={`${gridCols} px-4 py-2.5 text-xs uppercase tracking-widest text-text-muted`}>
          <div>{t('table.trigger')}</div>
          <div>{t('table.trend12h')}</div>
          <div className="text-right">{t('table.count24h')}</div>
          <div className="text-right">{t('table.allTime')}</div>
          <div className="text-right">{t('table.last')}</div>
          <div />
        </div>

        {rows.map((row) => {
          const key = row.group?.id ?? '__ungrouped__';
          const isCollapsed = collapsed.has(key);

          return (
            <div key={key}>
              <div className="flex items-center gap-2.5 border-t border-border bg-surface-elevated px-4 py-1.5">
                <button
                  type="button"
                  onClick={() => onToggleGroup(key)}
                  aria-expanded={!isCollapsed}
                  aria-label={t('table.toggleGroup', { name: row.label })}
                  className="rounded outline-none focus-visible:ring-2 focus-visible:ring-primary"
                >
                  {isCollapsed ? (
                    <ChevronRight className="size-3.5 shrink-0 text-text-muted" />
                  ) : (
                    <ChevronDown className="size-3.5 shrink-0 text-text-muted" />
                  )}
                </button>
                <span className="shrink-0 text-text-secondary" style={{ color: row.color }}>
                  {iconForGroup(row.icon)}
                </span>
                {row.group ? (
                  <button
                    type="button"
                    onClick={() => onOpenGroup(row.group!.id)}
                    className="rounded font-semibold text-text-primary outline-none hover:underline focus-visible:ring-2 focus-visible:ring-primary"
                  >
                    {row.label}
                  </button>
                ) : (
                  <span className="font-semibold text-text-primary">{row.label}</span>
                )}
                <span className="font-mono text-xs text-text-muted">{row.triggers.length}</span>
                <div className="flex-1" />
                <span className="text-xs text-text-secondary tabular-nums">
                  {t('table.todayAllTime', {
                    today: row.count24h.toLocaleString(),
                    allTime: row.totalEvents.toLocaleString(),
                  })}
                </span>
              </div>

              {!isCollapsed &&
                row.triggers.map((triggerRow) => (
                  <div
                    key={triggerRow.trigger.id}
                    className={`${gridCols} border-t border-border px-4 py-1.5 pl-11 hover:bg-surface-hover`}
                  >
                    <div className="flex min-w-0 items-center gap-1.5">
                      <button
                        type="button"
                        onClick={() => onOpenTrigger(triggerRow.trigger.id)}
                        className="min-w-0 truncate rounded text-left font-mono text-xs text-text-primary outline-none hover:underline focus-visible:ring-2 focus-visible:ring-primary"
                      >
                        {triggerRow.trigger.name}
                      </button>
                      {hasNonAccountOwner(triggerRow.trigger) && (
                        <TriggerOwnerBadge
                          trigger={triggerRow.trigger}
                          className="max-w-[10rem] shrink-0"
                        />
                      )}
                    </div>
                    <SparklineCell
                      data={triggerRow.trend12h}
                      color={triggerRow.trigger.strokeColor || 'var(--color-primary)'}
                    />
                    <div className="text-right text-text-secondary tabular-nums">
                      {triggerRow.count24h.toLocaleString()}
                    </div>
                    <FlashValue
                      value={triggerRow.trigger.totalEvents}
                      className="text-right font-semibold tabular-nums"
                      defaultColorClass="text-primary"
                    />
                    <div className="text-right font-mono text-xs text-text-muted">
                      {formatLastSeen(triggerRow.lastEventAt, t, i18n.language)}
                    </div>
                    <button
                      type="button"
                      title={t('table.fireTitle')}
                      onClick={() => onFire(triggerRow.trigger)}
                      className="justify-self-end inline-flex items-center gap-1 rounded-md border border-border px-2 py-0.5 text-xs font-medium text-primary outline-none transition-colors hover:border-primary focus-visible:ring-2 focus-visible:ring-primary"
                    >
                      <Zap className="size-3" />
                      {t('table.fire')}
                    </button>
                  </div>
                ))}
            </div>
          );
        })}
      </div>
    </section>
  );
};

interface WallGridProps {
  rows: DashboardGroupRow[];
  onFire: (trigger: TriggerWithStats) => void;
  onOpenTrigger: (triggerId: string) => void;
  onOpenGroup: (groupId: string) => void;
}

const WallGrid: React.FC<WallGridProps> = ({ rows, onFire, onOpenTrigger, onOpenGroup }) => {
  const { t, i18n } = useTranslation('dashboard');

  return (
    <div className="flex flex-col gap-2.5">
      {rows.map((row) => {
        const key = row.group?.id ?? '__ungrouped__';
        return (
          <section key={key} className="flex flex-col gap-2.5">
            <div className="flex items-center gap-2.5">
              <span className="text-text-secondary" style={{ color: row.color }}>
                {iconForGroup(row.icon)}
              </span>
              {row.group ? (
                <button
                  type="button"
                  onClick={() => onOpenGroup(row.group!.id)}
                  className="rounded text-sm font-semibold text-text-primary outline-none hover:underline focus-visible:ring-2 focus-visible:ring-primary"
                >
                  {row.label}
                </button>
              ) : (
                <span className="text-sm font-semibold text-text-primary">{row.label}</span>
              )}
              <span className="font-mono text-xs text-text-muted">{row.triggers.length}</span>
              <div className="h-px flex-1 bg-border" />
              <span className="text-xs text-text-secondary tabular-nums">
                {row.totalEvents.toLocaleString()}
              </span>
            </div>

            <div className="grid grid-cols-[repeat(auto-fill,minmax(180px,1fr))] gap-2.5">
              {row.triggers.map((triggerRow) => (
                <div
                  key={triggerRow.trigger.id}
                  className="flex flex-col gap-1.5 rounded-lg border border-border bg-surface px-3.5 py-3 transition-colors hover:bg-surface-hover"
                  style={{ borderTop: `2px solid ${triggerRow.trigger.strokeColor || 'var(--color-primary)'}` }}
                >
                  <div className="flex min-w-0 items-center gap-1.5">
                    <button
                      type="button"
                      onClick={() => onOpenTrigger(triggerRow.trigger.id)}
                      className="min-w-0 truncate rounded text-left font-mono text-xs text-text-secondary outline-none hover:underline focus-visible:ring-2 focus-visible:ring-primary"
                    >
                      {triggerRow.trigger.name}
                    </button>
                    {hasNonAccountOwner(triggerRow.trigger) && (
                      <TriggerOwnerBadge
                        trigger={triggerRow.trigger}
                        className="max-w-[10rem] shrink-0"
                      />
                    )}
                  </div>
                  <div className="flex items-end justify-between gap-2">
                    <FlashValue
                      value={triggerRow.trigger.totalEvents}
                      className="text-3xl font-bold leading-none tracking-tight tabular-nums"
                      defaultColorClass="text-text-primary"
                    />
                    <SparklineCell
                      data={triggerRow.trend12h}
                      color={triggerRow.trigger.strokeColor || 'var(--color-primary)'}
                      className="w-16"
                    />
                  </div>
                  <div className="flex items-center justify-between gap-2 text-xs text-text-muted">
                    <span>
                      {t('wall.todayLast', {
                        today: triggerRow.count24h.toLocaleString(),
                        last: formatLastSeen(triggerRow.lastEventAt, t, i18n.language),
                      })}
                    </span>
                    <button
                      type="button"
                      title={t('wall.fireTitle')}
                      onClick={() => onFire(triggerRow.trigger)}
                      className="rounded text-primary outline-none transition-colors hover:text-primary-hover focus-visible:ring-2 focus-visible:ring-primary"
                    >
                      <Zap className="size-4" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </section>
        );
      })}
    </div>
  );
};

export const DashboardPage: React.FC = () => {
  const { t } = useTranslation('dashboard');
  const navigate = useNavigate();
  const { open: openCreateTrigger } = useCreateTriggerModal();
  const {
    triggers,
    groups,
    isLoading,
    error,
    refetch,
    kpis,
    eventsPerMinute,
    chart,
    isChartLoading,
    chartError,
    refetchChart,
    chartType,
    setChartType,
    chartWindowLabel,
    intervalUnit,
    intervalOptions,
    effectiveInterval,
    timeRange,
    handleTimeRangeChange,
    setChartInterval,
    customFrom,
    setCustomFrom,
    customTo,
    setCustomTo,
    groupRows,
    feed,
    handleTrigger,
  } = useDashboardViewModel();

  const [view, setView] = useState<DashboardView>('overview');
  const [isCreateGroupOpen, setIsCreateGroupOpen] = useState(false);
  const [collapsedGroups, setCollapsedGroups] = useState<Set<string>>(new Set());

  const toggleGroup = (key: string) => {
    setCollapsedGroups((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  const fire = (trigger: TriggerWithStats) => {
    handleTrigger(trigger.id, trigger.eventMode);
  };

  const hasTriggers = triggers.length > 0;

  return (
    <div className="flex flex-col gap-5">
      {/* Header */}
      <div className="flex flex-wrap items-baseline gap-3">
        <h1 className="font-display text-2xl font-bold tracking-tight text-text-primary">
          {t('title')}
        </h1>
        <span className="text-sm text-text-secondary">
          {t('subtitle', {
            count: triggers.length,
            triggers: triggers.length,
            groups: groups.length,
          })}
        </span>
        <div className="flex-1" />
        <div className="flex rounded-md border border-border bg-background p-0.5">
          {VIEWS.map((entry) => (
            <button
              key={entry.value}
              type="button"
              aria-pressed={view === entry.value}
              onClick={() => setView(entry.value)}
              className={`rounded-sm px-3 py-1 text-sm font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-primary ${
                view === entry.value
                  ? 'bg-primary text-primary-fg'
                  : 'text-text-secondary hover:text-text-primary'
              }`}
            >
              {t(entry.labelKey)}
            </button>
          ))}
        </div>
        <Button
          variant="outline"
          size="sm"
          icon={<FolderPlus className="size-3.5" />}
          onClick={() => setIsCreateGroupOpen(true)}
        >
          {t('newGroup')}
        </Button>
      </div>

      {/* Loading */}
      {isLoading && (
        <div aria-busy="true" className="flex flex-col gap-5">
          <Skeleton className="h-[26px] w-[220px]" />

          <div className="grid grid-cols-[repeat(auto-fit,minmax(170px,1fr))] gap-3">
            {Array.from({ length: 4 }).map((_, index) => (
              <div
                key={index}
                className="flex h-[100px] flex-col gap-1.5 rounded-lg border border-border bg-surface px-4 py-3.5"
              >
                <Skeleton className="h-2.5 w-2/5" />
                <Skeleton className="h-[26px] w-3/5" />
                <Skeleton className="h-2.5 w-1/2" />
              </div>
            ))}
          </div>

          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <div className="flex flex-col gap-3.5 rounded-lg border border-border bg-surface p-4">
              <div className="flex flex-wrap items-center gap-3.5">
                <div className="flex min-w-40 flex-1 flex-col gap-1.5">
                  <Skeleton className="h-4 w-32" />
                  <Skeleton className="h-2.5 w-24" />
                </div>
                <div className="flex flex-wrap items-center gap-1.5">
                  <Skeleton className="h-6 w-16 rounded-md" />
                  <Skeleton className="h-6 w-12 rounded-md" />
                  <Skeleton className="h-6 w-20 rounded-md" />
                </div>
              </div>
              <div className="flex h-[170px] items-end gap-[3px]">
                {SKELETON_BAR_HEIGHTS.map((height, index) => (
                  <div
                    key={index}
                    data-chart-bar=""
                    aria-hidden="true"
                    className="flex-1 animate-pulse rounded-sm bg-surface-elevated"
                    style={{ height: `${height}%` }}
                  />
                ))}
              </div>
            </div>

            <div className="flex flex-col rounded-lg border border-border bg-surface">
              <div className="px-4 pt-3.5 pb-2.5">
                <Skeleton className="h-3 w-24" />
              </div>
              {Array.from({ length: 8 }).map((_, index) => (
                <div key={index} className="flex items-center gap-2.5 border-t border-border px-4 py-1.5">
                  <Skeleton className="h-2.5 w-10" />
                  <Skeleton className="h-2.5 flex-1" />
                  <Skeleton className="h-2.5 w-16" />
                </div>
              ))}
            </div>
          </div>

          <div className="rounded-lg border border-border bg-surface">
            <div className="grid grid-cols-[minmax(0,1.6fr)_90px_80px_100px_70px_70px] items-center gap-3 px-4 py-2.5">
              {Array.from({ length: 6 }).map((_, index) => (
                <Skeleton key={index} className="h-2.5" />
              ))}
            </div>
            {Array.from({ length: 8 }).map((_, index) => (
              <div
                key={index}
                data-table-row=""
                className="grid grid-cols-[minmax(0,1.6fr)_90px_80px_100px_70px_70px] items-center gap-3 border-t border-border px-4 py-1.5"
              >
                <Skeleton
                  className={`h-2.5 ${SKELETON_ROW_WIDTHS[index % SKELETON_ROW_WIDTHS.length]}`}
                />
                <Skeleton className="h-2.5" />
                <Skeleton className="h-2.5" />
                <Skeleton className="h-2.5" />
                <Skeleton className="h-2.5" />
                <Skeleton className="h-2.5" />
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Error */}
      {!isLoading && error && (
        <ErrorState
          title={t('error.title')}
          description={t('error.description')}
          onRetry={refetch}
          retryLabel={t('error.retry')}
        />
      )}

      {/* Empty */}
      {!isLoading && !error && !hasTriggers && (
        <div className="flex flex-col items-center gap-2.5 rounded-lg border border-dashed border-border-strong bg-surface px-5 py-14 text-center">
          <div className="grid size-11 place-items-center rounded-xl bg-primary/15 text-primary">
            <Zap className="size-5" />
          </div>
          <p className="text-xl font-bold text-text-primary">{t('empty.title')}</p>
          <p className="max-w-[440px] text-text-secondary">{t('empty.description')}</p>
          <div className="mt-1.5 flex flex-wrap items-center justify-center gap-2">
            <Button icon={<Plus className="size-4" />} onClick={openCreateTrigger}>
              {t('empty.newTrigger')}
            </Button>
            <Button variant="outline" onClick={() => navigate('/docs')}>
              {t('empty.readDocs')}
            </Button>
          </div>
        </div>
      )}

      {/* Content */}
      {!isLoading && !error && hasTriggers && (
        <>
          {/* KPI row */}
          <div className="grid grid-cols-[repeat(auto-fit,minmax(170px,1fr))] gap-3">
            <KpiCard
              label={t('kpis.eventsToday')}
              value={kpis.eventsToday.toLocaleString()}
              sub={t('kpis.eventsTodaySub', { count: groups.length })}
              size="lg"
            />
            <KpiCard
              label={t('kpis.rightNow')}
              value={eventsPerMinute}
              sub={t('kpis.rightNowSub')}
              size="lg"
            />
            <KpiCard
              label={t('kpis.activeTriggers')}
              value={kpis.activeTriggers}
              sub={t('kpis.activeTriggersSub', { count: triggers.length })}
              size="lg"
            />
            <KpiCard
              label={t('kpis.busiestToday')}
              value={kpis.busiestToday ?? t('table.noLast')}
              sub={
                kpis.busiestToday
                  ? t('kpis.busiestTodaySub', { value: kpis.busiestCount.toLocaleString() })
                  : undefined
              }
              size="lg"
            />
          </div>

          {view === 'overview' ? (
            <>
              <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
                <section className="flex flex-col gap-3.5 rounded-lg border border-border bg-surface p-4 min-w-0">
                  <div className="flex flex-wrap items-center gap-3.5">
                    <div className="min-w-40 flex-1">
                      <h2 className="font-semibold text-text-primary">
                        {t('chart.title', { interval: t(`chart.intervals.${intervalUnit}`) })}
                      </h2>
                      <p className="text-xs text-text-muted">{chartWindowLabel}</p>
                    </div>
                    <div className="flex flex-wrap items-center gap-1.5">
                      <select
                        aria-label={t('chart.range')}
                        value={timeRange}
                        onChange={(event) => handleTimeRangeChange(event.target.value as TimeRange)}
                        className={CONTROL_CLASS}
                      >
                        {TIME_RANGES.map((range) => (
                          <option key={range} value={range}>
                            {range === 'custom' ? t('chart.customRange') : range}
                          </option>
                        ))}
                      </select>
                      {timeRange === 'custom' && (
                        <>
                          <input
                            type="date"
                            aria-label={t('chart.customFrom')}
                            value={customFrom}
                            onChange={(event) => setCustomFrom(event.target.value)}
                            className={CONTROL_CLASS}
                          />
                          <span className="text-text-muted">→</span>
                          <input
                            type="date"
                            aria-label={t('chart.customTo')}
                            value={customTo}
                            onChange={(event) => setCustomTo(event.target.value)}
                            className={CONTROL_CLASS}
                          />
                        </>
                      )}
                      <select
                        aria-label={t('chart.interval')}
                        value={effectiveInterval}
                        onChange={(event) => setChartInterval(event.target.value as StatsInterval)}
                        className={CONTROL_CLASS}
                      >
                        {intervalOptions.map((option) => (
                          <option key={option} value={option}>
                            {option}
                          </option>
                        ))}
                      </select>
                      <ChartTypeToggle value={chartType} onChange={setChartType} />
                    </div>
                    <div className="flex flex-wrap items-center gap-3">
                      {chart.series.map((series) => (
                        <span
                          key={series.key}
                          className="flex items-center gap-1.5 text-xs text-text-secondary"
                        >
                          <span
                            className="h-2 w-2 rounded-sm"
                            style={{ backgroundColor: series.color }}
                          />
                          {series.label}
                        </span>
                      ))}
                    </div>
                  </div>
                  {chartError ? (
                    <div className="flex flex-col items-center justify-center gap-2 py-10 text-center">
                      <p className="text-sm text-text-muted">{t('chart.error')}</p>
                      <Button variant="outline" size="sm" onClick={() => void refetchChart()}>
                        {t('chart.retry')}
                      </Button>
                    </div>
                  ) : isChartLoading ? (
                    <div aria-busy="true" className="flex h-[170px] items-end gap-[3px]">
                      {SKELETON_BAR_HEIGHTS.map((height, index) => (
                        <div
                          key={index}
                          data-chart-bar=""
                          aria-hidden="true"
                          className="flex-1 animate-pulse rounded-sm bg-surface-elevated"
                          style={{ height: `${height}%` }}
                        />
                      ))}
                    </div>
                  ) : (
                    <StackedBars
                      data={chart.data}
                      series={chart.series}
                      chartType={chartType}
                      height={170}
                    />
                  )}
                </section>

                <LiveStream
                  events={feed}
                  triggers={triggers}
                  onOpenExplorer={() => navigate('/explore')}
                  onOpenTrigger={(triggerId) => navigate(`/trigger/${triggerId}`)}
                />
              </div>

              <OverviewTable
                rows={groupRows}
                collapsed={collapsedGroups}
                onToggleGroup={toggleGroup}
                onFire={fire}
                onOpenTrigger={(triggerId) => navigate(`/trigger/${triggerId}`)}
                onOpenGroup={(groupId) => navigate(`/group/${groupId}`)}
              />
            </>
          ) : (
            <WallGrid
              rows={groupRows}
              onFire={fire}
              onOpenTrigger={(triggerId) => navigate(`/trigger/${triggerId}`)}
              onOpenGroup={(groupId) => navigate(`/group/${groupId}`)}
            />
          )}
        </>
      )}

      <CreateGroupModal
        isOpen={isCreateGroupOpen}
        onClose={() => setIsCreateGroupOpen(false)}
      />
    </div>
  );
};
