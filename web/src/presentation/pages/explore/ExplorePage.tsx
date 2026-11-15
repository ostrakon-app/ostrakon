import { Search, ListFilter, Users, SearchX, Loader2 } from 'lucide-react';
import React, { useState, useEffect, useRef, useCallback, useMemo } from 'react';
import { events, track } from '../../../lib/umami';
import { useTranslation } from 'react-i18next';
import { TIME_RANGES, TimeRange } from '../../../shared/constants/config';
import { PublicTriggerCard } from '../../components/features/PublicTriggerCard';
import { Toggle } from '../../components/ui/Toggle';
import { usePublicTriggers } from '../../hooks/usePublicTriggers';
import { useAuthStore } from '../../stores/authStore';

type SortBy = 'events_desc' | 'events_asc' | 'default';

// Debounce hook
function useDebounce<T>(value: T, delay: number): T {
  const [debouncedValue, setDebouncedValue] = useState<T>(value);

  useEffect(() => {
    const handler = setTimeout(() => {
      setDebouncedValue(value);
    }, delay);

    return () => {
      clearTimeout(handler);
    };
  }, [value, delay]);

  return debouncedValue;
}

export const ExplorePage: React.FC = () => {
  const { t } = useTranslation('common');
  // Mirrors the shell decision in PublicShell (App.tsx:42). The store's
  // `isAuthenticated` flag is not cleared when the access token expires, so it
  // cannot be used to tell which shell wraps this page.
  const accessToken = useAuthStore((state) => state.accessToken);
  const tokenExpiry = useAuthStore((state) => state.tokenExpiry);
  const isInsideAppShell = !!accessToken && !!tokenExpiry && Date.now() < tokenExpiry;
  const [searchQuery, setSearchQuery] = useState('');
  const [tagFilter, setTagFilter] = useState('');
  const [allowPublicEventsOnly, setAllowPublicEventsOnly] = useState(false);
  const [showFilters, setShowFilters] = useState(false);
  const [timeRange, setTimeRange] = useState<TimeRange>('7d');
  const [sortBy, setSortBy] = useState<SortBy>('default');

  const SORT_OPTIONS: { value: SortBy; label: string }[] = [
    { value: 'default', label: t('explore.sortOptions.default') },
    { value: 'events_desc', label: t('explore.sortOptions.mostActive') },
    { value: 'events_asc', label: t('explore.sortOptions.leastActive') },
  ];

  const debouncedSearch = useDebounce(searchQuery, 300);
  const debouncedTags = useDebounce(tagFilter, 300);

  useEffect(() => {
    if (debouncedSearch) track(events.exploreSearch);
  }, [debouncedSearch]);

  const {
    data,
    isLoading,
    isFetchingNextPage,
    hasNextPage,
    fetchNextPage,
  } = usePublicTriggers({
    search: debouncedSearch || undefined,
    tags: debouncedTags || undefined,
    allowPublicEvents: allowPublicEventsOnly || undefined,
    timeRange,
  });

  // Infinite scroll observer
  const observerRef = useRef<IntersectionObserver | null>(null);
  const loadMoreRef = useCallback((node: HTMLDivElement | null) => {
    if (isLoading || isFetchingNextPage) return;

    if (observerRef.current) {
      observerRef.current.disconnect();
    }

    observerRef.current = new IntersectionObserver((entries) => {
      if (entries[0].isIntersecting && hasNextPage) {
        fetchNextPage();
      }
    });

    if (node) {
      observerRef.current.observe(node);
    }
  }, [isLoading, isFetchingNextPage, hasNextPage, fetchNextPage]);

  // Flatten pages into single array
  const triggers = data?.pages.flatMap((page) => page.triggers) ?? [];
  const total = data?.pages[0]?.total ?? 0;

  // Sort triggers based on sortBy (using totalEvents for all-time count)
  const sortedTriggers = useMemo(() => {
    const list = [...triggers];
    if (sortBy === 'events_desc') {
      return list.sort((a, b) => b.totalEvents - a.totalEvents);
    } else if (sortBy === 'events_asc') {
      return list.sort((a, b) => a.totalEvents - b.totalEvents);
    }
    return list;
  }, [triggers, sortBy]);

  // Check if any filter is active (excluding default timeRange)
  const hasActiveFilters = tagFilter || allowPublicEventsOnly || timeRange !== '7d' || sortBy !== 'default';

  return (
    <div className={isInsideAppShell ? 'flex flex-col gap-6' : 'flex flex-col gap-6 p-4 max-w-7xl mx-auto w-full'}>
        {/* Search & Filter */}
        <section className="flex flex-col gap-4">
          <div className="relative">
            <Search className="w-5 h-5 absolute left-3 top-1/2 -translate-y-1/2 text-text-secondary" />
            <input
              className="w-full rounded-md border border-border bg-surface py-3 pl-10 pr-4 text-text-primary placeholder:text-text-secondary focus:border-primary focus:ring-2 focus:ring-primary outline-none"
              placeholder={t('explore.searchPlaceholder')}
              type="text"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
            />
          </div>
          <div className="flex items-center gap-3">
            <button
              onClick={() => setShowFilters(!showFilters)}
              className={`flex flex-1 items-center justify-center gap-2 rounded-md border px-4 py-2.5 text-sm font-medium transition-colors ${
                showFilters
                  ? 'border-primary bg-primary/10 text-primary'
                  : 'border-border bg-surface text-text-primary hover:bg-surface-hover'
              }`}
            >
              <ListFilter className="w-5 h-5" />
              <span>{t('explore.filters')}</span>
              {hasActiveFilters && (
                <span className="ml-1 px-1.5 py-0.5 bg-primary text-text-primary text-xs rounded-full">
                  {[tagFilter, allowPublicEventsOnly, timeRange !== '7d', sortBy !== 'default'].filter(Boolean).length}
                </span>
              )}
            </button>
            <div className="flex flex-1 items-center justify-center gap-2 rounded-md border border-border bg-surface px-4 py-2.5 text-sm font-medium text-text-secondary">
              <Users className="w-5 h-5" />
              <span>{t('explore.triggerCount', { count: total })}</span>
            </div>
          </div>

          {/* Filter Panel */}
          {showFilters && (
            <div className="rounded-lg border border-border bg-surface p-4 space-y-4">
              <div>
                <label className="text-text-secondary text-sm font-medium block mb-2">
                  {t('explore.filterByTags')}
                </label>
                <input
                  className="w-full rounded-md border border-border bg-background py-2 px-3 text-text-primary placeholder:text-text-muted text-sm focus:border-primary focus:ring-2 focus:ring-primary outline-none"
                  placeholder={t('explore.tagPlaceholder')}
                  type="text"
                  value={tagFilter}
                  onChange={(e) => setTagFilter(e.target.value)}
                />
              </div>
              <div className="flex items-center justify-between">
                <div>
                  <p className="text-text-primary text-sm">{t('explore.onlyOpenTriggers')}</p>
                  <p className="text-text-muted text-xs">{t('explore.onlyOpenTriggersDesc')}</p>
                </div>
                <Toggle
                  checked={allowPublicEventsOnly}
                  onChange={setAllowPublicEventsOnly}
                />
              </div>

              {/* Time Period Selector */}
              <div>
                <label className="text-text-secondary text-sm font-medium block mb-2">
                  {t('explore.timePeriod')}
                </label>
                <div className="flex gap-2">
                  {TIME_RANGES.map((range) => (
                    <button
                      key={range}
                      onClick={() => setTimeRange(range)}
                      className={`px-3 py-1.5 text-sm font-medium rounded-md transition-colors ${
                        timeRange === range
                          ? 'bg-primary text-text-primary'
                          : 'bg-surface-hover text-text-secondary hover:text-text-primary hover:bg-surface-hover/80'
                      }`}
                    >
                      {range}
                    </button>
                  ))}
                </div>
              </div>

              {/* Sort Selector */}
              <div>
                <label className="text-text-secondary text-sm font-medium block mb-2">
                  {t('explore.sortBy')}
                </label>
                <select
                  value={sortBy}
                  onChange={(e) => setSortBy(e.target.value as SortBy)}
                  className="w-full rounded-md border border-border bg-background py-2 px-3 text-text-primary text-sm focus:border-primary focus:ring-primary outline-none"
                >
                  {SORT_OPTIONS.map((option) => (
                    <option key={option.value} value={option.value}>
                      {option.label}
                    </option>
                  ))}
                </select>
              </div>

              {hasActiveFilters && (
                <button
                  onClick={() => {
                    setTagFilter('');
                    setAllowPublicEventsOnly(false);
                    setTimeRange('7d');
                    setSortBy('default');
                  }}
                  className="text-sm text-text-secondary hover:text-text-primary underline"
                >
                  {t('explore.resetFilters')}
                </button>
              )}
            </div>
          )}
        </section>

        <h2 className="text-text-primary text-lg font-bold">{t('explore.publicTriggers')}</h2>

        <section className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
          {isLoading && sortedTriggers.length === 0 && (
            <p className="text-text-secondary col-span-full text-center py-10">{t('explore.loadingTriggers')}</p>
          )}

          {!isLoading && sortedTriggers.length === 0 && (
            <div className="col-span-full text-center py-10">
              <SearchX className="w-8 h-8 text-text-muted mb-2" />
              <p className="text-text-secondary">{t('explore.noTriggersFound')}</p>
              {(searchQuery || tagFilter || allowPublicEventsOnly) && (
                <p className="text-text-muted text-sm mt-1">{t('explore.tryAdjusting')}</p>
              )}
            </div>
          )}

          {sortedTriggers.map((trigger) => (
            <PublicTriggerCard key={trigger.id} trigger={trigger} />
          ))}
        </section>

        {/* Infinite scroll trigger */}
        <div ref={loadMoreRef} className="h-10 flex items-center justify-center">
          {isFetchingNextPage && (
            <Loader2 className="w-5 h-5 animate-spin text-text-secondary" />
          )}
        </div>
    </div>
  );
};
