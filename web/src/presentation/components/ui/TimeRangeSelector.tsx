import { ChevronDown, ChevronUp, CalendarRange, ArrowLeft } from 'lucide-react';
import React, { useState, useRef, useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { events, track } from '@/lib/umami';
import { TimeRange, TIME_RANGE_GROUPS } from '@/shared/constants/config';
import { CustomDateRange, formatDateForInput, parseDateFromInput } from '@/shared/types/dateRange';

interface TimeRangeSelectorProps {
  value: TimeRange;
  onChange: (range: TimeRange) => void;
  customRange?: CustomDateRange | null;
  onCustomRangeChange?: (range: CustomDateRange) => void;
}

const TIME_RANGE_LABELS: Record<Exclude<TimeRange, 'custom'>, string> = {
  '1h': '1h',
  '6h': '6h',
  '12h': '12h',
  '24h': '24h',
  '7d': '7d',
  '30d': '30d',
  '90d': '90d',
  '6m': '6m',
  '1y': '1y',
};

export const TimeRangeSelector: React.FC<TimeRangeSelectorProps> = ({
  value,
  onChange,
  customRange,
  onCustomRangeChange,
}) => {
  const { t } = useTranslation('triggers');
  const [isOpen, setIsOpen] = useState(false);
  const [showCustomPicker, setShowCustomPicker] = useState(false);
  const [customFrom, setCustomFrom] = useState<string>('');
  const [customTo, setCustomTo] = useState<string>('');
  const dropdownRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const handleClickOutside = (event: MouseEvent) => {
      if (dropdownRef.current && !dropdownRef.current.contains(event.target as Node)) {
        setIsOpen(false);
        setShowCustomPicker(false);
      }
    };

    document.addEventListener('mousedown', handleClickOutside);
    return () => document.removeEventListener('mousedown', handleClickOutside);
  }, []);

  useEffect(() => {
    if (customRange) {
      setCustomFrom(formatDateForInput(customRange.from));
      setCustomTo(formatDateForInput(customRange.to));
    }
  }, [customRange]);

  const getDisplayValue = () => {
    if (value === 'custom' && customRange) {
      const fromStr = customRange.from.toLocaleDateString('fr-FR', { day: '2-digit', month: 'short' });
      const toStr = customRange.to.toLocaleDateString('fr-FR', { day: '2-digit', month: 'short' });
      return `${fromStr} - ${toStr}`;
    }
    return TIME_RANGE_LABELS[value as Exclude<TimeRange, 'custom'>] || value;
  };

  const handleRangeSelect = (range: TimeRange) => {
    if (range === 'custom') {
      setShowCustomPicker(true);
      const now = new Date();
      const weekAgo = new Date(now.getTime() - 7 * 24 * 60 * 60 * 1000);
      setCustomFrom(formatDateForInput(weekAgo));
      setCustomTo(formatDateForInput(now));
    } else {
      track(events.timeRangeChange, { range });
      onChange(range);
      setIsOpen(false);
      setShowCustomPicker(false);
    }
  };

  const handleApplyCustomRange = () => {
    if (customFrom && customTo && onCustomRangeChange) {
      const fromDate = parseDateFromInput(customFrom);
      const toDate = parseDateFromInput(customTo);
      toDate.setHours(23, 59, 59, 999);

      if (fromDate <= toDate) {
        onCustomRangeChange({ from: fromDate, to: toDate });
        track(events.timeRangeChange, { range: 'custom' });
        onChange('custom');
        setIsOpen(false);
        setShowCustomPicker(false);
      }
    }
  };

  const renderRangeGroup = (ranges: readonly string[], label: string) => (
    <div className="py-1">
      <div className="px-3 py-1 text-xs font-medium text-text-muted uppercase tracking-wider">
        {label}
      </div>
      <div className="grid grid-cols-4 gap-1 px-2">
        {ranges.map((range) => (
          <button
            key={range}
            onClick={() => handleRangeSelect(range as TimeRange)}
            className={`px-2 py-1.5 text-xs font-medium rounded transition-all ${
              value === range
                ? 'bg-primary text-white'
                : 'text-text-secondary hover:bg-surface-hover hover:text-text-primary'
            }`}
          >
            {TIME_RANGE_LABELS[range as Exclude<TimeRange, 'custom'>]}
          </button>
        ))}
      </div>
    </div>
  );

  return (
    <div className="relative" ref={dropdownRef}>
      <button
        onClick={() => setIsOpen(!isOpen)}
        className="flex items-center gap-2 px-3 py-1.5 text-xs font-semibold rounded-lg bg-surface-hover border border-border text-text-primary hover:bg-surface transition-all"
      >
        <span>{getDisplayValue()}</span>
        {isOpen ? <ChevronUp className="w-4 h-4" /> : <ChevronDown className="w-4 h-4" />}
      </button>

      {isOpen && (
        <div className="absolute right-0 mt-2 w-64 bg-surface border border-border rounded-xl z-20 overflow-hidden">
          {!showCustomPicker ? (
            <>
              {renderRangeGroup(TIME_RANGE_GROUPS.short, t('details.timeRanges.groups.short', 'Short'))}
              <div className="border-t border-border" />
              {renderRangeGroup(TIME_RANGE_GROUPS.medium, t('details.timeRanges.groups.medium', 'Medium'))}
              <div className="border-t border-border" />
              {renderRangeGroup(TIME_RANGE_GROUPS.long, t('details.timeRanges.groups.long', 'Long'))}
              <div className="border-t border-border" />
              <div className="p-2">
                <button
                  onClick={() => handleRangeSelect('custom')}
                  className={`w-full flex items-center gap-2 px-3 py-2 text-xs font-medium rounded-lg transition-all ${
                    value === 'custom'
                      ? 'bg-primary text-white'
                      : 'text-text-secondary hover:bg-surface-hover hover:text-text-primary'
                  }`}
                >
                  <CalendarRange className="w-4 h-4" />
                  {t('details.timeRanges.custom', 'Custom')}
                </button>
              </div>
            </>
          ) : (
            <div className="p-3 space-y-3">
              <button
                onClick={() => setShowCustomPicker(false)}
                className="flex items-center gap-1 text-xs text-text-secondary hover:text-text-primary transition-colors"
              >
                <ArrowLeft className="w-4 h-4" />
                {t('details.customRange.back', 'Back')}
              </button>
              <div className="space-y-2">
                <div>
                  <label className="block text-xs text-text-muted mb-1">
                    {t('details.customRange.from', 'From')}
                  </label>
                  <input
                    type="date"
                    value={customFrom}
                    onChange={(e) => setCustomFrom(e.target.value)}
                    className="w-full px-3 py-2 text-sm bg-surface-hover border border-border rounded-lg text-text-primary focus:outline-none focus:ring-2 focus:ring-primary"
                  />
                </div>
                <div>
                  <label className="block text-xs text-text-muted mb-1">
                    {t('details.customRange.to', 'To')}
                  </label>
                  <input
                    type="date"
                    value={customTo}
                    onChange={(e) => setCustomTo(e.target.value)}
                    className="w-full px-3 py-2 text-sm bg-surface-hover border border-border rounded-lg text-text-primary focus:outline-none focus:ring-2 focus:ring-primary"
                  />
                </div>
              </div>
              <button
                onClick={handleApplyCustomRange}
                disabled={!customFrom || !customTo}
                className="w-full px-3 py-2 text-sm font-medium bg-primary text-white rounded-lg hover:bg-primary/90 disabled:opacity-50 disabled:cursor-not-allowed transition-all"
              >
                {t('details.customRange.apply', 'Apply')}
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  );
};
