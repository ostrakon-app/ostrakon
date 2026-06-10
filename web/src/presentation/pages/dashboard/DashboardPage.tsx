import { Folder, Plus, Zap } from 'lucide-react';
import React, { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { CreateGroupModal } from '../../components/features/CreateGroupModal';
import { GroupCard } from '../../components/features/GroupCard';
import { StatsCard } from '../../components/features/StatsCard';
import { TriggerCard } from '../../components/features/TriggerCard';
import { LiveStatusBubble } from '../../components/ui/LiveStatusBubble';
import { useSSEAllEvents, useCreateTriggerModal } from '../../hooks';
import {
  useDashboardViewModel,
  type FilterType,
  type SortType,
} from '../../viewModels/useDashboardViewModel';

const FILTERS: { value: FilterType; labelKey: string }[] = [
  { value: 'all', labelKey: 'filters.all' },
  { value: 'groups', labelKey: 'filters.groups' },
  { value: 'triggers', labelKey: 'filters.triggers' },
];

const SORTS: { value: SortType; labelKey: string }[] = [
  { value: 'recent', labelKey: 'sort.recent' },
  { value: 'active', labelKey: 'sort.active' },
  { value: 'name', labelKey: 'sort.name' },
];

export const DashboardPage: React.FC = () => {
  const { t } = useTranslation(['dashboard', 'triggers']);
  const { open: openCreateTrigger } = useCreateTriggerModal();
  const {
    items,
    totalCount,
    filter,
    setFilter,
    sort,
    setSort,
    isLoading,
    globalStats,
    handleTrigger,
    isTriggerLimitReached,
  } = useDashboardViewModel();
  const { connectionState, lastHeartbeat } = useSSEAllEvents();
  const [isCreateGroupOpen, setIsCreateGroupOpen] = useState(false);
  const [isDropdownOpen, setIsDropdownOpen] = useState(false);
  const dropdownRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!isDropdownOpen) return;

    const handleClickOutside = (e: MouseEvent) => {
      if (dropdownRef.current && !dropdownRef.current.contains(e.target as Node)) {
        setIsDropdownOpen(false);
      }
    };
    const handleEscape = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setIsDropdownOpen(false);
    };

    document.addEventListener('mousedown', handleClickOutside);
    document.addEventListener('keydown', handleEscape);
    return () => {
      document.removeEventListener('mousedown', handleClickOutside);
      document.removeEventListener('keydown', handleEscape);
    };
  }, [isDropdownOpen]);

  return (
    <div className="flex flex-col gap-6 max-w-7xl mx-auto w-full">
      {/* Page Header */}
      <div className="flex items-center justify-between">
        <h1 className="font-display text-2xl font-bold text-text-primary">
          {t('title', 'Dashboard')}
        </h1>
        <Button
          onClick={openCreateTrigger}
          disabled={isTriggerLimitReached}
          className="hidden sm:flex items-center gap-2"
        >
          <Plus className="w-4 h-4" />
          {t('triggers.createNew', 'New Trigger')}
        </Button>
      </div>

      {/* Stats row */}
      <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
        <StatsCard
          label={t('stats.totalEventsAllTime', 'Total Events')}
          value={isLoading ? '-' : globalStats.totalEvents}
        />
        <StatsCard
          label={t('stats.totalEventsRecent', 'Events (period)')}
          value={isLoading ? '-' : globalStats.periodEvents}
        />
        <StatsCard
          label={t('stats.mostActiveTrigger', 'Most Active Trigger')}
          value={isLoading ? '-' : globalStats.mostActive}
        />
      </div>

      {/* Filter + Sort chips */}
      {!isLoading && totalCount > 0 && (
        <div className="flex items-center justify-between gap-4 flex-wrap">
          <div className="flex items-center gap-2">
            {FILTERS.map((f) => (
              <button
                key={f.value}
                onClick={() => setFilter(f.value)}
                className={`px-3 py-1.5 rounded-full text-sm font-medium transition-colors ${
                  filter === f.value
                    ? 'bg-primary text-white'
                    : 'bg-surface text-text-secondary hover:bg-surface-hover hover:text-text-primary'
                }`}
              >
                {t(f.labelKey)}
              </button>
            ))}
            <Badge variant="secondary" className="text-xs ml-1">
              {items.length}
            </Badge>
          </div>
          <div className="flex items-center gap-2">
            {SORTS.map((s) => (
              <button
                key={s.value}
                onClick={() => setSort(s.value)}
                className={`px-3 py-1.5 rounded-full text-sm font-medium transition-colors ${
                  sort === s.value
                    ? 'bg-primary text-white'
                    : 'bg-surface text-text-secondary hover:bg-surface-hover hover:text-text-primary'
                }`}
              >
                {t(s.labelKey)}
              </button>
            ))}
          </div>
        </div>
      )}

      {/* Unified grid */}
      <section className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
        {isLoading && (
          <p className="text-text-secondary col-span-full text-center py-10 font-sans">
            {t('triggers.loading', 'Loading...')}
          </p>
        )}

        {!isLoading &&
          items.map((item) =>
            item.type === 'group' ? (
              <GroupCard key={`group-${item.data.id}`} group={item.data} />
            ) : (
              <div key={`trigger-${item.data.id}`} className="relative group">
                <TriggerCard
                  trigger={item.data}
                  variant="dashboard"
                  onTrigger={() =>
                    handleTrigger(item.data.id, item.data.eventMode)
                  }
                />
              </div>
            )
          )}

        {/* "+" card with dropdown */}
        {!isLoading && (
          <div className="relative" ref={dropdownRef}>
            <button
              onClick={() => setIsDropdownOpen((prev) => !prev)}
              className="w-full flex flex-col gap-4 rounded-xl p-4 border-2 border-dashed border-border hover:border-primary hover:bg-surface/50 transition-all items-center justify-center min-h-[200px] group/create cursor-pointer"
            >
              <div className="size-12 rounded-full bg-surface flex items-center justify-center group-hover/create:bg-primary/20 transition-colors">
                <Plus className="w-5 h-5 text-text-secondary group-hover/create:text-primary" />
              </div>
              <p className="text-text-secondary font-medium font-sans group-hover/create:text-text-primary transition-colors">
                {t('create', 'Create new...')}
              </p>
            </button>

            {isDropdownOpen && (
              <div className="absolute bottom-full mb-2 left-1/2 -translate-x-1/2 bg-surface border border-border rounded-lg shadow-lg z-50 overflow-hidden min-w-[180px]">
                <button
                  onClick={() => {
                    if (!isTriggerLimitReached) {
                      openCreateTrigger();
                      setIsDropdownOpen(false);
                    }
                  }}
                  disabled={isTriggerLimitReached}
                  className={`w-full flex items-center gap-3 px-4 py-3 text-sm transition-colors ${
                    isTriggerLimitReached
                      ? 'text-text-secondary opacity-50 cursor-not-allowed'
                      : 'text-text-primary hover:bg-surface-hover'
                  }`}
                >
                  <Zap className="w-4 h-4 text-primary" />
                  {t('triggers.createNew', 'New Trigger')}
                </button>
                <button
                  onClick={() => {
                    setIsCreateGroupOpen(true);
                    setIsDropdownOpen(false);
                  }}
                  className="w-full flex items-center gap-3 px-4 py-3 text-sm text-text-primary hover:bg-surface-hover transition-colors"
                >
                  <Folder className="w-4 h-4 text-primary" />
                  {t('triggers:groups.create.title', 'New Group')}
                </button>
              </div>
            )}
          </div>
        )}
      </section>

      <LiveStatusBubble state={connectionState} lastHeartbeat={lastHeartbeat} />

      <CreateGroupModal
        isOpen={isCreateGroupOpen}
        onClose={() => setIsCreateGroupOpen(false)}
      />
    </div>
  );
};
