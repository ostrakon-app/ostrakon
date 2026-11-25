import { Zap, Loader2 } from 'lucide-react';
import { motion } from 'motion/react';
import React, { useState, useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { useGlobalClicker } from '../../hooks/useGlobalClicker';

function relativeTime(d: Date): string {
  const s = Math.floor((Date.now() - d.getTime()) / 1000);
  if (s < 5) return 'just now';
  if (s < 60) return `${s}s ago`;
  return `${Math.floor(s / 60)}m ago`;
}

export function GlobalClickerDemo() {
  const {
    count,
    isLoading,
    isConnected,
    increment,
    isPending,
    triggerName,
    lastEvent,
  } = useGlobalClicker();
  const { t } = useTranslation('common');

  const [feed, setFeed] = useState<{ key: string; time: Date }[]>([]);

  // Prepend each new event to the feed (adjusted during render, keyed on the
  // event identity, so no extra render pass is needed)
  const [seenEvent, setSeenEvent] = useState<typeof lastEvent>(null);
  const [feedSeq, setFeedSeq] = useState(0);
  if (lastEvent !== seenEvent) {
    setSeenEvent(lastEvent);
    if (lastEvent) {
      setFeedSeq(feedSeq + 1);
      setFeed(prev =>
        [
          { key: `${lastEvent.eventTime}-${feedSeq}`, time: new Date(lastEvent.eventTime) },
          ...prev,
        ].slice(0, 5),
      );
    }
  }

  // Force re-render for relative time updates
  const [, setTick] = useState(0);
  useEffect(() => {
    if (feed.length === 0) return;
    const id = setInterval(() => setTick(t => t + 1), 1000);
    return () => clearInterval(id);
  }, [feed.length]);

  return (
    <div className="rounded-lg border border-border/50 bg-surface/60 backdrop-blur-md p-6 w-full">
      {/* Header */}
      <div className="flex items-center justify-between mb-5">
        <div className="flex items-center gap-2">
          {isConnected ? (
            <>
              <span className="relative flex h-2 w-2">
                <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-success opacity-75" />
                <span className="relative inline-flex rounded-full h-2 w-2 bg-success" />
              </span>
              <span className="text-xs font-medium text-success uppercase tracking-wide">{t('landing.globalClicker.live')}</span>
            </>
          ) : (
            <span className="text-xs font-medium text-text-secondary uppercase tracking-wide">{t('landing.globalClicker.connecting')}</span>
          )}
        </div>
        <span className="text-sm font-medium text-text-secondary">{triggerName}</span>
        <div className="px-2.5 py-1 rounded-full bg-primary/10 border border-primary/20 text-xs font-semibold text-primary-text tabular-nums">
          {isLoading ? '—' : count.toLocaleString()}
        </div>
      </div>

      {/* Count display */}
      <div className="text-center mb-6">
        <p className="font-display font-bold text-4xl md:text-5xl text-text-primary tabular-nums">
          {isLoading ? '—' : count.toLocaleString()}
        </p>
        <p className="text-text-secondary text-sm mt-1">{t('landing.globalClicker.totalEventsFired')}</p>
      </div>

      {/* Fire button */}
      <button
        onClick={() => increment()}
        disabled={isPending || isLoading}
        className="w-full flex items-center justify-center gap-2 px-4 py-3 rounded-md bg-primary hover:bg-primary/90 text-primary-fg font-semibold text-sm transition-all active:scale-95 disabled:opacity-60 disabled:cursor-not-allowed disabled:active:scale-100"
      >
        {isPending ? (
          <Loader2 className="w-4 h-4 animate-spin" />
        ) : (
          <Zap className="w-4 h-4" />
        )}
        {t('landing.globalClicker.fireEvent')}
      </button>

      {/* Feed */}
      <div className="mt-5">
        <p className="text-xs font-medium text-text-secondary uppercase tracking-wide mb-2">{t('landing.globalClicker.recentEvents')}</p>
        <div className="border-t border-border/40 pt-2 space-y-1.5">
          {feed.length === 0 && isConnected ? (
            <p className="text-text-secondary text-xs">{t('landing.globalClicker.waitingForEvents')}</p>
          ) : (
            feed.map(item => (
              <motion.div
                key={item.key}
                initial={{ opacity: 0, x: -8 }}
                animate={{ opacity: 1, x: 0 }}
                transition={{ duration: 0.2 }}
                className="flex items-center gap-2 text-xs text-text-secondary"
              >
                <span className="w-1 h-1 rounded-full bg-primary/60 shrink-0" />
                <span>{relativeTime(item.time)}</span>
              </motion.div>
            ))
          )}
        </div>
      </div>
    </div>
  );
}
