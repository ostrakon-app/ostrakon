import { Building2, Zap } from 'lucide-react';
import React, { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import { MetadataFilters } from '@/domain/entities/Event';
import { SSEConnectionState } from '@/domain/entities/SSEEvent';
import { Badge } from '@/presentation/components/ui/Badge';
import { Button } from '@/presentation/components/ui/Button';
import { NotFound } from '@/presentation/components/ui/NotFound';
import { Skeleton } from '@/presentation/components/ui/Skeleton';
import { Tabs, type TabItem } from '@/presentation/components/ui/Tabs';
import { useBatchedTriggerEvent } from '@/presentation/hooks/useBatchedTriggerEvent';
import { useGroups } from '@/presentation/hooks/useGroups';
import { useMetadataSchema } from '@/presentation/hooks/useMetadataSchema';
import { useHasManagePermission } from '@/presentation/hooks/usePermissions';
import { useSSETriggerEvents } from '@/presentation/hooks/useSSE';
import { useTenants } from '@/presentation/hooks/useTenants';
import { useTriggerEvents } from '@/presentation/hooks/useTriggerEvents';
import { useTriggerDetailsViewModel } from '@/presentation/viewModels/useTriggerDetailsViewModel';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { TriggerEventsTab } from './TriggerEventsTab';
import { TriggerExploreTab } from './TriggerExploreTab';
import { TriggerIntegrateTab } from './TriggerIntegrateTab';
import { TriggerOverviewTab } from './TriggerOverviewTab';
import { TriggerSettingsTab } from './TriggerSettingsTab';

const BASE_TABS = ['overview', 'events', 'explore', 'integrate'] as const;

const FLASH_DURATION_MS = 700;

export const TriggerDetailsPage: React.FC = () => {
  const { t } = useTranslation('triggers');
  const { id } = useParams<{ id: string }>();
  const [searchParams, setSearchParams] = useSearchParams();
  const { hasManagePermission, isOwner } = useHasManagePermission(id || '');
  const { format: formatDate } = useDateFormatter();
  const { data: groups } = useGroups();
  const { data: tenants = [] } = useTenants();
  const {
    trigger,
    timeRange,
    setTimeRange,
    chartFrom,
    chartInterval,
    setChartInterval,
    intervalOptions,
    chartType,
    setChartType,
    customDateRange,
    setCustomDateRange,
    isLoading,
    totalCount,
    formatBucket,
  } = useTriggerDetailsViewModel(id);
  const { connectionState } = useSSETriggerEvents(id);
  const { trigger: triggerEvent, isSending } = useBatchedTriggerEvent(250);
  const [metadataFilters, setMetadataFilters] = useState<MetadataFilters>({});
  const [isFlashing, setIsFlashing] = useState(false);
  const flashTimer = useRef<number | null>(null);
  const { data: metadataSchema, isLoading: isLoadingSchema } = useMetadataSchema(id);

  const {
    data: eventsData,
    isLoading: isLoadingEvents,
    isFetchingNextPage,
    hasNextPage,
    fetchNextPage,
  } = useTriggerEvents(id, {
    timeRange,
    customRange: customDateRange,
    filter:
      Object.keys(metadataFilters).length > 0 ? JSON.stringify(metadataFilters) : undefined,
  });

  const group = groups?.find((entry) => entry.id === trigger?.groupId);
  const tenant =
    trigger?.ownerType === 'tenant' && trigger.ownerId
      ? tenants.find((entry) => entry.id === trigger.ownerId)
      : undefined;
  const tenantLabel = tenant?.name ?? trigger?.ownerId?.slice(0, 8);

  useEffect(
    () => () => {
      if (flashTimer.current) window.clearTimeout(flashTimer.current);
    },
    [],
  );

  const allowedTabs = hasManagePermission
    ? [...BASE_TABS, 'settings']
    : [...BASE_TABS];
  const requestedTab = searchParams.get('tab') ?? 'overview';
  const activeTab = allowedTabs.includes(requestedTab as (typeof allowedTabs)[number])
    ? requestedTab
    : 'overview';

  const handleTabChange = (tab: string) => {
    const next = new URLSearchParams(searchParams);
    next.set('tab', tab);
    setSearchParams(next, { replace: true });
  };

  const events = eventsData?.pages.flatMap((page) => page.events) ?? [];
  const isLive = connectionState === SSEConnectionState.CONNECTED;

  const handleFire = (count: number) => {
    if (!id || !trigger) return;
    Array.from({ length: count }).forEach(() =>
      triggerEvent(id, undefined, trigger.eventMode, trigger.maxBatchSize)
    );
    setIsFlashing(true);
    if (flashTimer.current) window.clearTimeout(flashTimer.current);
    flashTimer.current = window.setTimeout(() => setIsFlashing(false), FLASH_DURATION_MS);
  };

  if (!trigger && !isLoading) {
    return (
      <div className="flex h-full items-center justify-center p-10">
        <NotFound title={t('details.notFound')} description={t('details.notFoundDesc')} />
      </div>
    );
  }

  if (!trigger) {
    return (
      <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="h-12 w-40" />
        <Skeleton className="h-10 w-full" />
        <Skeleton className="h-72 w-full" />
      </div>
    );
  }

  const tabs: TabItem[] = [
    {
      id: 'overview',
      label: t('tabs.overview'),
      content: (
        <TriggerOverviewTab
          trigger={trigger}
          isLoading={isLoading}
          totalCount={totalCount}
          timeRange={timeRange}
          onTimeRangeChange={setTimeRange}
          chartFrom={chartFrom}
          interval={chartInterval}
          intervalOptions={intervalOptions}
          onIntervalChange={setChartInterval}
          chartType={chartType}
          onChartTypeChange={setChartType}
          customDateRange={customDateRange}
          onCustomDateRangeChange={setCustomDateRange}
          formatBucket={formatBucket}
          formatDate={formatDate}
        />
      ),
    },
    {
      id: 'events',
      label: t('tabs.events'),
      content: (
        <TriggerEventsTab
          events={events}
          isLoading={isLoadingEvents}
          isFetchingNextPage={isFetchingNextPage}
          hasNextPage={hasNextPage ?? false}
          onLoadMore={() => void fetchNextPage()}
          filters={metadataFilters}
          onFiltersChange={setMetadataFilters}
          metadataSchema={metadataSchema}
          isLoadingSchema={isLoadingSchema}
        />
      ),
    },
    {
      id: 'explore',
      label: t('tabs.explore'),
      content: (
        <TriggerExploreTab
          events={events}
          metadataSchema={metadataSchema}
          color={trigger.color ?? 'var(--color-primary)'}
          isLoading={isLoadingEvents}
          timeRange={timeRange}
        />
      ),
    },
    {
      id: 'integrate',
      label: t('tabs.integrate'),
      content: <TriggerIntegrateTab trigger={trigger} />,
    },
  ];

  if (hasManagePermission) {
    tabs.push({
      id: 'settings',
      label: t('tabs.settings'),
      content: <TriggerSettingsTab trigger={trigger} canManageAccess={isOwner} />,
    });
  }

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <div className="flex flex-wrap items-start gap-4">
        <div className="flex min-w-[240px] flex-1 flex-col gap-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <span
              aria-hidden="true"
              className="size-2.5 rounded-sm"
              style={{ backgroundColor: trigger.color ?? 'var(--color-primary)' }}
            />
            <h1 className="font-mono text-xl font-semibold tracking-tight text-text-primary">
              {trigger.name}
            </h1>
            <Badge variant={isLive ? 'success' : 'neutral'}>
              <span
                aria-hidden="true"
                className={`mr-1 size-1.5 rounded-full ${isLive ? 'animate-pulse bg-success' : 'bg-text-muted'}`}
              />
              {isLive ? t('header.live') : t('header.offline')}
            </Badge>
            {trigger.ownerType === 'tenant' && trigger.ownerId && (
              <Link
                to={`/orgs/${trigger.ownerId}`}
                className="rounded-full outline-none focus-visible:ring-2 focus-visible:ring-primary"
              >
                <Badge
                  variant="neutral"
                  icon={<Building2 className="size-3" aria-hidden="true" />}
                  title={tenant?.name ?? trigger.ownerId}
                >
                  {t('header.tenant', { name: tenantLabel })}
                </Badge>
              </Link>
            )}
            <span className="text-xs text-text-muted">
              {t('header.context', {
                group: group?.name ?? t('header.noGroup'),
                mode: t(`create.eventMode.${trigger.eventMode}`),
              })}
            </span>
          </div>
          <p
            className={`text-display font-bold tracking-tight tabular-nums transition-colors ${
              isFlashing ? 'text-success' : 'text-primary'
            }`}
          >
            {isLoading ? '…' : trigger.totalEvents.toLocaleString()}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button
            onClick={() => handleFire(1)}
            disabled={isSending || trigger.eventMode === 'batch'}
            title={trigger.eventMode === 'batch' ? t('header.batchOnlyHint') : undefined}
            icon={<Zap className="size-4" />}
          >
            {t('header.fire')}
          </Button>
          <Button
            variant="outline"
            onClick={() => handleFire(5)}
            disabled={isSending || trigger.eventMode === 'click'}
            title={trigger.eventMode === 'click' ? t('header.clickOnlyHint') : undefined}
          >
            {t('header.fireTimes', { count: 5 })}
          </Button>
          <Button
            variant="outline"
            onClick={() => handleFire(10)}
            disabled={isSending || trigger.eventMode === 'click'}
            title={trigger.eventMode === 'click' ? t('header.clickOnlyHint') : undefined}
          >
            {t('header.fireTimes', { count: 10 })}
          </Button>
          {(trigger.eventMode === 'click' || trigger.eventMode === 'batch') && (
            <span className="w-full text-right text-xs text-text-muted">
              {trigger.eventMode === 'click'
                ? t('header.clickOnlyHint')
                : t('header.batchOnlyHint')}
            </span>
          )}
        </div>
      </div>

      <Tabs items={tabs} value={activeTab} onValueChange={handleTabChange} />
    </div>
  );
};
