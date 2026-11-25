import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  buildCustomRange,
  formatDay,
  MAX_PAGE_RANGE_DAYS,
  PAGE_RANGE_PRESETS,
  validateCustomRange,
  type PageRangePreset,
} from '@/domain/models/pageRange';
import { events, track } from '@/lib/umami';
import { SegmentedControl } from '@/presentation/components/ui/SegmentedControl';
import type { PageRangeState } from '@/presentation/hooks/usePageRange';
import { TimeRange } from '@/shared/constants/config';

const DAY_MS = 86_400_000;
const DEFAULT_CUSTOM_DAYS = 7;

const INPUT_CLASS =
  'border-border bg-surface-hover text-text-primary focus-visible:ring-primary rounded-md border px-2.5 py-1.5 text-sm focus-visible:ring-2 focus-visible:outline-none';

interface PageRangePickerProps {
  range: PageRangeState;
  className?: string;
}

/**
 * The range of the whole Overview: 1h / 24h / 7d / 30d or a custom window of at
 * most 30 days (the API cap). Validated here, applied to the URL by the caller's
 * `usePageRange`.
 */
export const PageRangePicker: React.FC<PageRangePickerProps> = ({ range, className = '' }) => {
  const { t } = useTranslation('common');
  const [drafting, setDrafting] = useState(false);
  const [from, setFrom] = useState(() =>
    formatDay(range.customRange?.from ?? new Date(Date.now() - DEFAULT_CUSTOM_DAYS * DAY_MS)),
  );
  const [to, setTo] = useState(() => formatDay(range.customRange?.to ?? new Date()));

  // Re-seed the inputs when the applied custom range changes (back button, shared link).
  const [seenCustom, setSeenCustom] = useState(range.customRange);
  if (range.customRange !== seenCustom) {
    setSeenCustom(range.customRange);
    if (range.customRange) {
      setFrom(formatDay(range.customRange.from));
      setTo(formatDay(range.customRange.to));
    }
  }

  const showCustom = drafting || range.timeRange === 'custom';
  const error = showCustom ? validateCustomRange(from, to) : null;

  const handleChange = (value: string) => {
    if (value === 'custom') {
      setDrafting(true);
      return;
    }
    setDrafting(false);
    track(events.timeRangeChange, { range: value });
    range.setTimeRange(value as TimeRange);
  };

  const handleApply = () => {
    const custom = buildCustomRange(from, to);
    if (!custom || error) return;
    track(events.timeRangeChange, { range: 'custom' });
    range.setCustomRange(custom);
    setDrafting(false);
  };

  const options = [
    ...PAGE_RANGE_PRESETS.map((preset: PageRangePreset) => ({ value: preset, label: preset })),
    { value: 'custom', label: t('chartControls.custom') },
  ];

  return (
    <div className={`flex flex-wrap items-center gap-2 ${className}`}>
      <SegmentedControl
        aria-label={t('chartControls.range')}
        value={showCustom ? 'custom' : range.timeRange}
        onChange={handleChange}
        options={options}
      />
      {showCustom && (
        <div className="flex flex-wrap items-center gap-2">
          <label className="flex items-center gap-1.5">
            <span className="text-text-secondary text-xs">{t('chartControls.customFrom')}</span>
            <input
              type="date"
              value={from}
              onChange={(event) => setFrom(event.target.value)}
              className={INPUT_CLASS}
            />
          </label>
          <label className="flex items-center gap-1.5">
            <span className="text-text-secondary text-xs">{t('chartControls.customTo')}</span>
            <input
              type="date"
              value={to}
              onChange={(event) => setTo(event.target.value)}
              className={INPUT_CLASS}
            />
          </label>
          <button
            type="button"
            onClick={handleApply}
            disabled={error !== null}
            className="bg-primary text-primary-fg focus-visible:ring-primary rounded-md px-3 py-1.5 text-xs font-medium focus-visible:ring-2 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
          >
            {t('chartControls.customApply')}
          </button>
          {error && (
            <p role="alert" className="text-error text-xs">
              {t(`chartControls.errors.${error}`, { days: MAX_PAGE_RANGE_DAYS })}
            </p>
          )}
        </div>
      )}
    </div>
  );
};
