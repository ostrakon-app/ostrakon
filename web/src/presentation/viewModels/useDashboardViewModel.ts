import { useMemo, useCallback, useState } from 'react';
import { Group } from '../../domain/entities/Group';
import { EventMode, TriggerWithStats } from '../../domain/entities/Trigger';
import { calculateGlobalStatsFromTriggers } from '../../domain/models/statsModel';
import { useBatchedTriggerEvent } from '../hooks/useBatchedTriggerEvent';
import { useGroups } from '../hooks/useGroups';
import { useTriggers } from '../hooks/useTriggers';
import { useAuthStore } from '../stores/authStore';

export type DashboardItem =
  | { type: 'group'; data: Group }
  | { type: 'trigger'; data: TriggerWithStats };

export type FilterType = 'all' | 'groups' | 'triggers';
export type SortType = 'recent' | 'active' | 'name';

function getItemName(item: DashboardItem): string {
  return item.data.name;
}

function getItemTotalEvents(item: DashboardItem): number {
  return item.data.totalEvents;
}

function getItemCreatedAt(item: DashboardItem): string {
  return item.data.createdAt;
}

function sortItems(items: DashboardItem[], sort: SortType): DashboardItem[] {
  return [...items].sort((a, b) => {
    switch (sort) {
      case 'recent':
        return getItemCreatedAt(b).localeCompare(getItemCreatedAt(a));
      case 'active':
        return getItemTotalEvents(b) - getItemTotalEvents(a);
      case 'name':
        return getItemName(a).localeCompare(getItemName(b));
    }
  });
}

function filterItems(items: DashboardItem[], filter: FilterType): DashboardItem[] {
  if (filter === 'all') return items;
  return items.filter((item) => {
    if (filter === 'groups') return item.type === 'group';
    return item.type === 'trigger';
  });
}

export function useDashboardViewModel() {
  const { data: triggers, isLoading, error } = useTriggers();
  const { data: groups, isLoading: isLoadingGroups } = useGroups();
  const { trigger, pendingCount, isSending } = useBatchedTriggerEvent(300);
  const account = useAuthStore((s) => s.account);

  const [filter, setFilter] = useState<FilterType>('all');
  const [sort, setSort] = useState<SortType>('recent');

  const isTriggerLimitReached = useMemo(() => {
    if (!account?.limits) return false;
    if (account.limits.isUnlimited) return false;
    const triggerCount = triggers?.length ?? 0;
    return triggerCount >= account.limits.maxTriggers;
  }, [account?.limits, triggers?.length]);

  const globalStats = useMemo(() => {
    if (!triggers || triggers.length === 0) {
      return { periodEvents: 0, totalEvents: 0, mostActive: '-' };
    }
    return calculateGlobalStatsFromTriggers(triggers);
  }, [triggers]);

  const allItems = useMemo<DashboardItem[]>(() => {
    const items: DashboardItem[] = [];
    if (groups) {
      for (const g of groups) {
        items.push({ type: 'group', data: g });
      }
    }
    if (triggers) {
      for (const t of triggers) {
        items.push({ type: 'trigger', data: t });
      }
    }
    return items;
  }, [triggers, groups]);

  const filteredAndSorted = useMemo(() => {
    return sortItems(filterItems(allItems, filter), sort);
  }, [allItems, filter, sort]);

  const handleTrigger = useCallback(
    (triggerId: string, eventMode?: EventMode) => {
      trigger(triggerId, undefined, eventMode);
    },
    [trigger]
  );

  return {
    items: filteredAndSorted,
    totalCount: allItems.length,
    filter,
    setFilter,
    sort,
    setSort,
    isLoading: isLoading || isLoadingGroups,
    error,
    globalStats,
    handleTrigger,
    isTriggering: isSending,
    pendingCount,
    isTriggerLimitReached,
  };
}
