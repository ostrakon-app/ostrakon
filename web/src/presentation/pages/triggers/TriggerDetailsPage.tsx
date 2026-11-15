import { Zap } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams, useSearchParams } from 'react-router-dom';
import { MetadataFilters } from '@/domain/entities/Event';
import { SSEConnectionState } from '@/domain/entities/SSEEvent';
import { Badge } from '@/presentation/components/ui/Badge';
import { Button } from '@/presentation/components/ui/Button';
import { LiveStatusBubble } from '@/presentation/components/ui/LiveStatusBubble';
import { NotFound } from '@/presentation/components/ui/NotFound';
import { Skeleton } from '@/presentation/components/ui/Skeleton';
import { Tabs, type TabItem } from '@/presentation/components/ui/Tabs';
import { useBatchedTriggerEvent } from '@/presentation/hooks/useBatchedTriggerEvent';
import { useGroups } from '@/presentation/hooks/useGroups';
import { useMetadataSchema } from '@/presentation/hooks/useMetadataSchema';
import { useHasManagePermission } from '@/presentation/hooks/usePermissions';
import { useSSETriggerEvents } from '@/presentation/hooks/useSSE';
import { useTriggerEvents } from '@/presentation/hooks/useTriggerEvents';
import { useBreadcrumbStore } from '@/presentation/stores/breadcrumbStore';
import { useTriggerDetailsViewModel } from '@/presentation/viewModels/useTriggerDetailsViewModel';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { TriggerEventsTab } from './TriggerEventsTab';
import { TriggerExploreTab } from './TriggerExploreTab';
import { TriggerIntegrateTab } from './TriggerIntegrateTab';
import { TriggerOverviewTab } from './TriggerOverviewTab';
import { TriggerSettingsTab } from './TriggerSettingsTab';

const BASE_TABS = ['overview', 'events', 'explore', 'integrate'] as const;

export const TriggerDetailsPage: React.FC = () => {
  const { t } = useTranslation('triggers');
  const { id } = useParams<{ id: string }>();
  const [searchParams, setSearchParams] = useSearchParams();
  const { hasManagePermission } = useHasManagePermission(id || '');
  const { format: formatDate } = useDateFormatter();
  const { data: groups } = useGroups();
  const {
    trigger,
    timeRange,
    setTimeRange,
    chartType,
    setChartType,
    customDateRange,
    setCustomDateRange,
    isLoading,
    totalCount,
    formatBucket,
  } = useTriggerDetailsViewModel(id);
  const { connectionState, lastHeartbeat } = useSSETriggerEvents(id);
  const { trigger: triggerEvent, isSending } = useBatchedTriggerEvent(250);
  const [metadataFilters, setMetadataFilters] = useState<MetadataFilters>({});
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

  const setBreadcrumbs = useBreadcrumbStore((state) => state.setItems);
  const group = groups?.find((entry) => entry.id === trigger?.groupId);

  useEffect(() => {
    if (trigger) {
      setBreadcrumbs([
        { label: t('details.breadcrumb.dashboard'), path: '/dashboard' },
        ...(group ? [{ label: group.name, path: `/group/${group.id}` }] : []),
        { label: trigger.name },
      ]);
    }
  }, [trigger, group, setBreadcrumbs, t]);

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
      triggerEvent(id, undefined, trigger.eventMode)
    );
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
      content: <TriggerSettingsTab trigger={trigger} />,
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
            {group && <Badge variant="neutral">{group.name}</Badge>}
            <span className="text-xs text-text-muted">
              {t('header.mode', { mode: t(`create.eventMode.${trigger.eventMode}`) })}
            </span>
          </div>
          <p className="text-4xl font-bold leading-tight tracking-tight text-primary tabular-nums">
            {isLoading ? '…' : trigger.totalEvents.toLocaleString()}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {trigger.eventMode !== 'batch' && (
            <Button
              onClick={() => handleFire(1)}
              disabled={isSending}
              icon={<Zap className="size-4" />}
            >
              {t('header.fire')}
            </Button>
          )}
          {trigger.eventMode !== 'click' && (
            <>
              <Button variant="outline" onClick={() => handleFire(5)} disabled={isSending}>
                {t('header.fireTimes', { count: 5 })}
              </Button>
              <Button variant="outline" onClick={() => handleFire(10)} disabled={isSending}>
                {t('header.fireTimes', { count: 10 })}
              </Button>
            </>
          )}
        </div>
      </div>

      <Tabs items={tabs} value={activeTab} onValueChange={handleTabChange} />

      <LiveStatusBubble state={connectionState} lastHeartbeat={lastHeartbeat} />
    </div>
  );
};
