import { Loader2, Search, SearchX } from 'lucide-react';
import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { events, track } from '../../../lib/umami';
import { PublicTriggerCard } from '../../components/features/PublicTriggerCard';
import { Button } from '../../components/ui/Button';
import { ErrorState } from '../../components/ui/ErrorState';
import { Toggle } from '../../components/ui/Toggle';
import { usePublicTriggers } from '../../hooks/usePublicTriggers';
import { useAuthStore } from '../../stores/authStore';

type SortBy = 'active' | 'total' | 'new' | 'name';

// The design offers four windows; "all" means no lower bound, so the stats
// request drops its `from` parameter.
type ExploreRange = '24h' | '7d' | '30d' | 'all';

const SORT_OPTIONS: { value: SortBy; labelKey: string }[] = [
  { value: 'active', labelKey: 'explore.sortOptions.mostActive' },
  { value: 'total', labelKey: 'explore.sortOptions.mostEvents' },
  { value: 'new', labelKey: 'explore.sortOptions.newest' },
  { value: 'name', labelKey: 'explore.sortOptions.nameAsc' },
];

const RANGE_OPTIONS: { value: ExploreRange; labelKey: string }[] = [
  { value: '24h', labelKey: 'explore.rangeOptions.last24h' },
  { value: '7d', labelKey: 'explore.rangeOptions.last7d' },
  { value: '30d', labelKey: 'explore.rangeOptions.last30d' },
  { value: 'all', labelKey: 'explore.rangeOptions.allTime' },
];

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
  const [selectedTag, setSelectedTag] = useState('');
  const [allowPublicEventsOnly, setAllowPublicEventsOnly] = useState(false);
  const [range, setRange] = useState<ExploreRange>('24h');
  const [sortBy, setSortBy] = useState<SortBy>('active');

  const debouncedSearch = useDebounce(searchQuery, 300);

  useEffect(() => {
    if (debouncedSearch) track(events.exploreSearch);
  }, [debouncedSearch]);

  // "All time" has no bounded window: the payload already carries the total,
  // so skip the per-card stats aggregation instead of asking for a decade.
  const statsWindow = range === 'all' ? { skipStats: true } : { timeRange: range };

  const {
    data,
    isLoading,
    isError,
    refetch,
    isFetchingNextPage,
    hasNextPage,
    fetchNextPage,
  } = usePublicTriggers({
    search: debouncedSearch || undefined,
    tags: selectedTag || undefined,
    allowPublicEvents: allowPublicEventsOnly || undefined,
    ...statsWindow,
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
  const triggers = useMemo(
    () => data?.pages.flatMap((page) => page.triggers) ?? [],
    [data]
  );
  const total = data?.pages[0]?.total ?? 0;

  // The API exposes no tag vocabulary; chips are the union of the tags on the
  // loaded triggers. The selected tag is kept in the list so it stays clickable
  // when the filter narrows the results to nothing.
  const tagOptions = useMemo(() => {
    const tags = new Set<string>();
    triggers.forEach((trigger) => trigger.tags.forEach((tag) => tags.add(tag)));
    if (selectedTag) tags.add(selectedTag);
    return Array.from(tags).sort((a, b) => a.localeCompare(b));
  }, [triggers, selectedTag]);

  const sortedTriggers = useMemo(() => {
    const list = [...triggers];
    switch (sortBy) {
      case 'active':
        return list.sort((a, b) => b.count - a.count);
      case 'total':
        return list.sort((a, b) => b.totalEvents - a.totalEvents);
      case 'name':
        return list.sort((a, b) => a.name.localeCompare(b.name));
      case 'new':
      default:
        // The API already returns triggers ordered by created_at DESC.
        return list;
    }
  }, [triggers, sortBy]);

  const clearFilters = () => {
    setSearchQuery('');
    setSelectedTag('');
    setAllowPublicEventsOnly(false);
    setRange('24h');
    setSortBy('active');
  };

  return (
    <div className={isInsideAppShell ? 'flex flex-col gap-6' : 'flex w-full flex-col gap-6 p-4'}>
      {/* Header */}
      <div className="flex flex-wrap items-center gap-3">
        <div className="min-w-[200px] flex-1">
          <h1 className="text-2xl font-bold tracking-tight text-text-primary">
            {t('explore.title')}
          </h1>
          <p className="text-sm text-text-secondary">
            {t('explore.subtitle')}
            {total > 0 && (
              <span className="text-text-muted"> · {t('explore.triggerCount', { count: total })}</span>
            )}
          </p>
        </div>
        <div className="relative w-full sm:w-64">
          <Search className="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-text-muted" />
          <input
            className="h-[34px] w-full rounded-md border border-border bg-surface pr-3 pl-8 text-sm text-text-primary placeholder:text-text-muted focus-visible:ring-2 focus-visible:ring-primary focus-visible:outline-none"
            placeholder={t('explore.searchPlaceholder')}
            type="text"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
          />
        </div>
      </div>

      {/* Filters */}
      <div className="flex flex-wrap items-center gap-2">
        <div className="flex min-w-[240px] flex-1 flex-wrap gap-1.5">
          {tagOptions.map((tag) => {
            const selected = selectedTag === tag;
            return (
              <button
                key={tag}
                type="button"
                aria-pressed={selected}
                onClick={() => setSelectedTag(selected ? '' : tag)}
                className={`rounded-full border px-2.5 py-0.5 font-mono text-xs transition-colors focus-visible:ring-2 focus-visible:ring-primary focus-visible:outline-none ${
                  selected
                    ? 'border-primary text-primary'
                    : 'border-border text-text-secondary hover:border-border-strong hover:text-text-primary'
                }`}
              >
                #{tag}
              </button>
            );
          })}
        </div>

        <label className="flex items-center gap-2 text-sm text-text-secondary">
          <Toggle checked={allowPublicEventsOnly} onChange={setAllowPublicEventsOnly} />
          <span>{t('explore.onlyOpenTriggers')}</span>
        </label>

        <select
          aria-label={t('explore.timePeriod')}
          value={range}
          onChange={(e) => setRange(e.target.value as ExploreRange)}
          className="cursor-pointer rounded-md border border-border bg-background px-2 py-1 font-mono text-xs text-text-primary focus-visible:ring-2 focus-visible:ring-primary focus-visible:outline-none"
        >
          {RANGE_OPTIONS.map((option) => (
            <option key={option.value} value={option.value}>
              {t(option.labelKey)}
            </option>
          ))}
        </select>

        <select
          aria-label={t('explore.sortBy')}
          value={sortBy}
          onChange={(e) => setSortBy(e.target.value as SortBy)}
          className="cursor-pointer rounded-md border border-border bg-background px-2 py-1 font-mono text-xs text-text-primary focus-visible:ring-2 focus-visible:ring-primary focus-visible:outline-none"
        >
          {SORT_OPTIONS.map((option) => (
            <option key={option.value} value={option.value}>
              {t(option.labelKey)}
            </option>
          ))}
        </select>
      </div>

      <section className="grid grid-cols-[repeat(auto-fill,minmax(260px,1fr))] gap-3">
        {isError && (
          <ErrorState
            className="col-span-full"
            title={t('explore.loadError')}
            onRetry={() => refetch()}
          />
        )}

        {!isError && isLoading && sortedTriggers.length === 0 && (
          <p className="col-span-full py-10 text-center text-text-secondary">
            {t('explore.loadingTriggers')}
          </p>
        )}

        {!isError && !isLoading && sortedTriggers.length === 0 && (
          <div className="col-span-full flex flex-col items-center gap-2 rounded-xl border border-border bg-surface px-5 py-10 text-center">
            <SearchX className="size-6 text-text-secondary" />
            <p className="font-semibold text-text-primary">{t('explore.noTriggersFound')}</p>
            <p className="text-text-secondary">{t('explore.tryAdjusting')}</p>
            <Button variant="outline" className="mt-1.5" onClick={clearFilters}>
              {t('explore.clearFilters')}
            </Button>
          </div>
        )}

        {!isError && sortedTriggers.map((trigger) => (
          <PublicTriggerCard
            key={trigger.id}
            trigger={trigger}
            showInRange={range !== 'all'}
          />
        ))}
      </section>

      {/* Infinite scroll trigger */}
      <div ref={loadMoreRef} className="flex h-10 items-center justify-center">
        {isFetchingNextPage && (
          <Loader2 className="size-5 animate-spin text-text-secondary" />
        )}
      </div>
    </div>
  );
};
