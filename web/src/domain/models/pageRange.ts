import { TIME_RANGE_TO_FROM, TimeRange } from '../../shared/constants/config';
import { CustomDateRange, formatDateForApi } from '../../shared/types/dateRange';
import type { PaneWindow } from '../entities/Pane';

/** Presets of the page range picker; the API caps a window at 30 days. */
export const PAGE_RANGE_PRESETS = ['1h', '24h', '7d', '30d'] as const;
export type PageRangePreset = (typeof PAGE_RANGE_PRESETS)[number];

export const DEFAULT_PAGE_RANGE: PageRangePreset = '24h';
export const MAX_PAGE_RANGE_DAYS = 30;

const DAY_MS = 86_400_000;

export interface PageRange {
  timeRange: TimeRange;
  customRange: CustomDateRange | null;
}

export type CustomRangeError = 'invalid' | 'order' | 'tooLong';

const pad = (value: number): string => String(value).padStart(2, '0');

/** `YYYY-MM-DD` of the local calendar day (the day the user picked). */
export const formatDay = (date: Date): string =>
  `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;

const parseDay = (value: string | null): Date | null => {
  if (!value || !/^\d{4}-\d{2}-\d{2}$/.test(value)) return null;
  const date = new Date(`${value}T00:00:00`);
  return Number.isNaN(date.getTime()) ? null : date;
};

/** Custom days are inclusive: `to` is the end of its day. */
export const buildCustomRange = (from: string, to: string): CustomDateRange | null => {
  const fromDate = parseDay(from);
  const toDate = parseDay(to);
  if (!fromDate || !toDate) return null;
  toDate.setHours(23, 59, 59, 999);
  return { from: fromDate, to: toDate };
};

/** Validates a custom window: ordered and at most 30 days. */
export const validateCustomRange = (from: string, to: string): CustomRangeError | null => {
  const range = buildCustomRange(from, to);
  if (!range) return 'invalid';
  if (range.from.getTime() > range.to.getTime()) return 'order';
  if (range.to.getTime() - range.from.getTime() > MAX_PAGE_RANGE_DAYS * DAY_MS) return 'tooLong';
  return null;
};

/**
 * Reads the page range from the URL: `range=7d` or `from=YYYY-MM-DD&to=YYYY-MM-DD`.
 * Anything unreadable or out of bounds falls back to the default preset.
 */
export const parsePageRange = (params: URLSearchParams): PageRange => {
  const preset = params.get('range');
  if ((PAGE_RANGE_PRESETS as readonly string[]).includes(preset ?? '')) {
    return { timeRange: preset as PageRangePreset, customRange: null };
  }
  const from = params.get('from');
  const to = params.get('to');
  if (from && to && validateCustomRange(from, to) === null) {
    return { timeRange: 'custom', customRange: buildCustomRange(from, to) };
  }
  return { timeRange: DEFAULT_PAGE_RANGE, customRange: null };
};

/** Returns a copy of `params` carrying `range`; the default preset leaves the URL clean. */
export const writePageRange = (params: URLSearchParams, range: PageRange): URLSearchParams => {
  const next = new URLSearchParams(params);
  next.delete('range');
  next.delete('from');
  next.delete('to');
  if (range.timeRange === 'custom' && range.customRange) {
    next.set('from', formatDay(range.customRange.from));
    next.set('to', formatDay(range.customRange.to));
  } else if (range.timeRange !== DEFAULT_PAGE_RANGE) {
    next.set('range', range.timeRange);
  }
  return next;
};

export const pageRangeLabel = (range: PageRange): string =>
  range.timeRange === 'custom' && range.customRange
    ? `${formatDay(range.customRange.from)} - ${formatDay(range.customRange.to)}`
    : range.timeRange;

/** The window the events API reads for a page range (relative `from`, or absolute from/to). */
export const pageRangeWindow = (range: PageRange): PaneWindow => {
  if (range.timeRange === 'custom' && range.customRange) {
    return {
      from: formatDateForApi(range.customRange.from),
      to: formatDateForApi(range.customRange.to),
    };
  }
  const preset = range.timeRange === 'custom' ? DEFAULT_PAGE_RANGE : range.timeRange;
  return { from: TIME_RANGE_TO_FROM[preset] };
};
