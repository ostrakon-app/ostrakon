import { CalendarOff, X, ChevronDown, ChevronRight, Globe, Monitor, Download } from 'lucide-react';
import React, { useState, useMemo, useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import { TriggerEvent, MetadataFilters } from '../../../domain/entities/Event';
import { Button } from '../ui/Button';
import { Spinner } from '../ui/Spinner';

interface EventsLogProps {
  events: TriggerEvent[];
  isLoading: boolean;
  isFetchingNextPage: boolean;
  hasNextPage: boolean;
  onLoadMore: () => void;
  isEmpty: boolean;
  filters?: MetadataFilters;
  onRemoveFilter?: (field: string) => void;
}

function parseUA(ua: string): { browser: string; os: string } | null {
  if (!ua) return null;

  const browserMatch =
    ua.match(/(?:Firefox|Edg|Chrome|Safari|OPR|Opera)\/(\d+)/) ||
    ua.match(/MSIE (\d+)/);

  let browser = 'Unknown';
  if (browserMatch) {
    const name = browserMatch[0].startsWith('Edg') ? 'Edge'
      : browserMatch[0].startsWith('OPR') || browserMatch[0].startsWith('Opera') ? 'Opera'
      : browserMatch[0].split('/')[0];
    browser = `${name} ${browserMatch[1]}`;
  }

  const os = ua.includes('Windows NT') ? 'Windows'
    : ua.includes('Mac OS X') ? 'macOS'
    : ua.includes('Android') ? 'Android'
    : ua.includes('iOS') || ua.includes('iPhone') || ua.includes('iPad') ? 'iOS'
    : ua.includes('Linux') ? 'Linux'
    : 'Unknown';

  return { browser, os };
}

function ageInSeconds(time: string): number {
  return (Date.now() - new Date(time).getTime()) / 1000;
}

function groupByTime(events: TriggerEvent[]): { label: string; events: TriggerEvent[] }[] {
  const now = Date.now();
  const minute: TriggerEvent[] = [];
  const hour: TriggerEvent[] = [];
  const earlier: TriggerEvent[] = [];
  for (const e of events) {
    const age = (now - new Date(e.time).getTime()) / 1000;
    if (age < 60) minute.push(e);
    else if (age < 3600) hour.push(e);
    else earlier.push(e);
  }
  return [
    { label: 'Last minute', events: minute },
    { label: 'Last hour', events: hour },
    { label: 'Earlier', events: earlier },
  ].filter(g => g.events.length > 0);
}

function computeFacets(events: TriggerEvent[]) {
  const ipCounts: Record<string, number> = {};
  const browserCounts: Record<string, number> = {};
  const osCounts: Record<string, number> = {};
  const metaCounts: Record<string, Record<string, number>> = {};

  for (const e of events) {
    const ip = e.metadata?._source_ip as string;
    if (ip) ipCounts[ip] = (ipCounts[ip] || 0) + 1;

    const ua = e.metadata?._user_agent as string;
    if (ua) {
      const parsed = parseUA(ua);
      if (parsed) {
        browserCounts[parsed.browser] = (browserCounts[parsed.browser] || 0) + 1;
        osCounts[parsed.os] = (osCounts[parsed.os] || 0) + 1;
      }
    }

    for (const [k, v] of Object.entries(e.metadata || {})) {
      if (k.startsWith('_')) continue;
      if (!metaCounts[k]) metaCounts[k] = {};
      const sv = String(v);
      metaCounts[k][sv] = (metaCounts[k][sv] || 0) + 1;
    }
  }

  const topIp = Object.entries(ipCounts).sort((a, b) => b[1] - a[1])[0];
  const total = events.length;
  const topBrowser = Object.entries(browserCounts).sort((a, b) => b[1] - a[1])[0];
  const topOs = Object.entries(osCounts).sort((a, b) => b[1] - a[1])[0];

  const facets: { key: string; label: string; filterKey: string; filterValue: string }[] = [];
  if (topIp) facets.push({ key: 'ip', label: `${topIp[0]} · ${topIp[1]}`, filterKey: '_source_ip', filterValue: topIp[0] });
  if (topBrowser) facets.push({ key: 'browser', label: `${topBrowser[0]} · ${Math.round(topBrowser[1] / total * 100)}%`, filterKey: '_browser', filterValue: topBrowser[0] });
  if (topOs) facets.push({ key: 'os', label: `${topOs[0]} · ${Math.round(topOs[1] / total * 100)}%`, filterKey: '_os', filterValue: topOs[0] });

  for (const [k, vcounts] of Object.entries(metaCounts)) {
    const topV = Object.entries(vcounts).sort((a, b) => b[1] - a[1])[0];
    if (topV) facets.push({ key: `meta_${k}`, label: `${k}=${topV[0]} · ${topV[1]}`, filterKey: k, filterValue: topV[0] });
  }

  return facets;
}

export const EventsLog: React.FC<EventsLogProps> = ({
  events,
  isLoading,
  isFetchingNextPage,
  hasNextPage,
  onLoadMore,
  isEmpty,
  filters = {},
  onRemoveFilter,
}) => {
  const { t } = useTranslation('triggers');
  const { t: tc } = useTranslation('common');
  const [search, setSearch] = useState('');
  const [facetFilters, setFacetFilters] = useState<Record<string, string>>({});
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set(['Earlier']));

  const toggleGroup = useCallback((label: string) => {
    setCollapsed(prev => {
      const next = new Set(prev);
      if (next.has(label)) next.delete(label);
      else next.add(label);
      return next;
    });
  }, []);

  const facets = useMemo(() => computeFacets(events), [events]);

  const toggleFacet = useCallback((filterKey: string, filterValue: string) => {
    setFacetFilters(prev => {
      if (prev[filterKey] === filterValue) {
        const next = { ...prev };
        delete next[filterKey];
        return next;
      }
      return { ...prev, [filterKey]: filterValue };
    });
  }, []);

  const clearFacets = useCallback(() => setFacetFilters({}), []);

  const filteredEvents = useMemo(() => {
    const allFilters = { ...filters, ...facetFilters };
    let result = events;

    for (const [k, v] of Object.entries(allFilters)) {
      const sv = String(v);
      if (k === '_source_ip') {
        result = result.filter(e => e.metadata?._source_ip === sv);
      } else if (k === '_browser') {
        result = result.filter(e => {
          const ua = e.metadata?._user_agent as string;
          if (!ua) return false;
          const p = parseUA(ua);
          return p?.browser === sv;
        });
      } else if (k === '_os') {
        result = result.filter(e => {
          const ua = e.metadata?._user_agent as string;
          if (!ua) return false;
          const p = parseUA(ua);
          return p?.os === sv;
        });
      } else {
        result = result.filter(e => String(e.metadata?.[k]) === sv);
      }
    }

    if (search.trim()) {
      const q = search.toLowerCase();
      result = result.filter(e =>
        Object.values(e.metadata || {}).some(val => String(val).toLowerCase().includes(q))
      );
    }

    return result;
  }, [events, filters, facetFilters, search]);

  const handleExportCSV = useCallback(() => {
    const rows = [['time', 'ip', 'browser', 'os', 'metadata']];
    for (const e of filteredEvents) {
      const ip = String(e.metadata?._source_ip || '');
      const ua = e.metadata?._user_agent as string;
      const parsed = ua ? parseUA(ua) : null;
      const custom = Object.entries(e.metadata || {})
        .filter(([k]) => !k.startsWith('_'))
        .map(([k, v]) => `${k}=${v}`)
        .join(';');
      rows.push([e.time, ip, parsed?.browser || '', parsed?.os || '', custom]);
    }
    const csv = rows.map(r => r.map(c => `"${c}"`).join(',')).join('\n');
    const blob = new Blob([csv], { type: 'text/csv' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `events-${Date.now()}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  }, [filteredEvents]);

  if (isLoading) {
    return (
      <div className="flex items-center justify-center py-12">
        <Spinner size="md" className="text-text-secondary" />
      </div>
    );
  }

  if (isEmpty) {
    return (
      <div className="flex flex-col items-center justify-center py-12 text-center">
        <CalendarOff className="w-8 h-8 text-text-secondary mb-2" />
        <p className="text-text-secondary text-sm">
          {t('details.events.noEvents', 'No events in this time range')}
        </p>
      </div>
    );
  }

  const hasFacetFilters = Object.keys(facetFilters).length > 0;
  const groups = groupByTime(filteredEvents);

  return (
    <div className="space-y-3">

      {/* Zone 1 — Facets bar */}
      {facets.length > 0 && (
        <div className="flex items-center gap-2 flex-wrap min-h-10">
          {facets.map(facet => {
            const isActive = facetFilters[facet.filterKey] === facet.filterValue;
            return (
              <button
                key={facet.key}
                onClick={() => toggleFacet(facet.filterKey, facet.filterValue)}
                className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-full text-xs font-mono border transition-colors ${
                  isActive
                    ? 'bg-primary/20 text-primary-text border-primary/40'
                    : 'bg-surface border-border text-text-secondary hover:text-text-primary hover:border-border/80'
                }`}
              >
                {facet.label}
              </button>
            );
          })}
          {hasFacetFilters && (
            <button
              onClick={clearFacets}
              className="text-xs text-text-secondary hover:text-text-primary transition-colors underline underline-offset-2"
            >
              {tc('eventsLog.clear')}
            </button>
          )}
        </div>
      )}

      {/* Zone 2 — Toolbar */}
      <div className="flex items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <span className="text-xs font-mono text-text-secondary">
            {tc('eventsLog.events', { count: filteredEvents.length })}
          </span>
          <span className="w-1.5 h-1.5 rounded-full bg-accent-live animate-pulse" />
        </div>
        <div className="flex items-center gap-2">
          <div className="relative">
            <input
              type="text"
              value={search}
              onChange={e => setSearch(e.target.value)}
              placeholder={t('eventsLog.searchPlaceholder')}
              className="h-7 pl-3 pr-3 text-xs font-mono rounded-md border border-border bg-surface text-text-primary placeholder:text-text-secondary focus:outline-none focus:ring-1 focus:ring-primary/40 w-48"
            />
          </div>
          <button
            onClick={handleExportCSV}
            className="inline-flex items-center gap-1.5 h-7 px-2.5 rounded-md text-xs border border-border bg-surface text-text-secondary hover:text-text-primary hover:border-border/80 transition-colors"
          >
            <Download className="w-3.5 h-3.5" />
            {tc('eventsLog.exportCsv')}
          </button>
        </div>
      </div>

      {/* Prop filters chips */}
      {Object.keys(filters).length > 0 && (
        <div className="flex flex-wrap gap-2">
          {Object.entries(filters).map(([field, value]) => (
            <span
              key={field}
              className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs bg-primary/10 text-primary-text border border-primary/20"
            >
              <span className="font-medium">{field}:</span>
              <span>{String(value)}</span>
              {onRemoveFilter && (
                <button
                  onClick={() => onRemoveFilter(field)}
                  className="ml-0.5 hover:bg-primary/20 rounded-full p-0.5 transition-colors"
                >
                  <X className="w-3 h-3" />
                </button>
              )}
            </span>
          ))}
        </div>
      )}

      {/* Zone 3 — Grouped list */}
      {groups.length === 0 ? (
        <div className="flex flex-col items-center justify-center py-8 text-center">
          <CalendarOff className="w-6 h-6 text-text-secondary mb-2" />
          <p className="text-text-secondary text-sm">{tc('eventsLog.noMatching')}</p>
        </div>
      ) : (
        <div className="space-y-2">
          {groups.map(group => {
            const isCollapsed = collapsed.has(group.label);
            return (
              <div key={group.label}>
                <button
                  onClick={() => toggleGroup(group.label)}
                  className="flex items-center gap-1.5 w-full text-left py-1 text-xs font-medium text-text-secondary uppercase tracking-wider hover:text-text-primary transition-colors"
                >
                  {isCollapsed
                    ? <ChevronRight className="w-3.5 h-3.5 shrink-0" />
                    : <ChevronDown className="w-3.5 h-3.5 shrink-0" />
                  }
                  {tc('eventsLog.groupLabel', { label: group.label, count: group.events.length })}
                </button>

                {!isCollapsed && (
                  <div className="space-y-0.5 mt-1">
                    {group.events.map((event, index) => {
                      const customMetadata: Record<string, unknown> = {};
                      let sourceIp: string | undefined;
                      let userAgent: string | undefined;

                      for (const [key, value] of Object.entries(event.metadata || {})) {
                        if (key === '_source_ip') sourceIp = String(value);
                        else if (key === '_user_agent') userAgent = String(value);
                        else if (!key.startsWith('_')) customMetadata[key] = value;
                      }

                      const hasCustomMetadata = Object.keys(customMetadata).length > 0;
                      const parsed = userAgent ? parseUA(userAgent) : null;
                      const ageSeconds = ageInSeconds(event.time);
                      const isNew = ageSeconds < 10;

                      // Format time as HH:MM:SS
                      const d = new Date(event.time);
                      const timeStr = [
                        String(d.getHours()).padStart(2, '0'),
                        String(d.getMinutes()).padStart(2, '0'),
                        String(d.getSeconds()).padStart(2, '0'),
                      ].join(':');

                      return (
                        <div
                          key={`${event.time}-${index}`}
                          className={`flex items-center gap-3 px-3 rounded-md hover:bg-surface-hover/60 transition-colors border border-transparent hover:border-border/50 ${
                            isNew ? 'border-l-2 border-l-accent-live' : ''
                          }`}
                          style={{ minHeight: '28px' }}
                        >
                          {/* Timestamp */}
                          <span className="shrink-0 text-xs text-text-secondary tabular-nums font-mono w-16">
                            {timeStr}
                          </span>

                          {/* Custom metadata */}
                          <div className="flex-1 min-w-0 flex items-center gap-1.5 flex-wrap">
                            {hasCustomMetadata ? (
                              Object.entries(customMetadata).slice(0, 4).map(([key, value]) => (
                                <span
                                  key={key}
                                  className="inline-flex items-center gap-1 px-2 py-0.5 rounded text-xs bg-primary/10 border border-primary/20 text-primary-text max-w-[180px] truncate"
                                >
                                  <span className="text-primary-text/60 shrink-0">{key}</span>
                                  <span className="font-medium truncate">{String(value)}</span>
                                </span>
                              ))
                            ) : (
                              <span className="text-xs text-text-secondary/50 italic">{tc('eventsLog.noMetadata')}</span>
                            )}
                          </div>

                          {/* System metadata */}
                          <div className="shrink-0 flex items-center gap-1.5">
                            {sourceIp && (
                              <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-xs bg-surface border border-border text-text-secondary font-mono">
                                <Globe className="w-3 h-3 text-text-secondary" />
                                {sourceIp}
                              </span>
                            )}
                            {parsed && (
                              <span
                                className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-xs bg-surface border border-border text-text-secondary"
                                title={userAgent}
                              >
                                <Monitor className="w-3 h-3 text-text-secondary" />
                                {parsed.browser} · {parsed.os}
                              </span>
                            )}
                          </div>
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}

      {hasNextPage && (
        <div className="pt-4 flex justify-center">
          <Button
            variant="secondary"
            onClick={onLoadMore}
            isLoading={isFetchingNextPage}
            icon={<ChevronDown className="w-5 h-5" />}
          >
            {t('details.events.loadMore', 'Load More')}
          </Button>
        </div>
      )}
    </div>
  );
};
