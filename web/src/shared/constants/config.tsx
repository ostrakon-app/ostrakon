import {
  Bell,
  Clock,
  Cloud,
  Cpu,
  Database,
  Folder,
  Globe,
  Heart,
  Home,
  Layers,
  MousePointerClick,
  Server,
  Star,
  Zap,
} from 'lucide-react';
import { CustomDateRange, calculateCustomInterval } from '../types/dateRange';

export const API_CONFIG = {
  BASE_URL: import.meta.env.VITE_API_BASE_URL || '/api/v1',
} as const;

export const AVAILABLE_COLORS = [
  {
    hex: '#ef4444',
    name: 'Red',
    tailwind: { text: 'text-chart-1', bg: 'bg-chart-1/20', stroke: 'var(--color-chart-1)' },
  },
  {
    hex: '#3b82f6',
    name: 'Blue',
    tailwind: { text: 'text-chart-3', bg: 'bg-chart-3/20', stroke: 'var(--color-chart-3)' },
  },
  {
    hex: '#22c55e',
    name: 'Green',
    tailwind: { text: 'text-chart-6', bg: 'bg-chart-6/20', stroke: 'var(--color-chart-6)' },
  },
  {
    hex: '#a855f7',
    name: 'Purple',
    tailwind: { text: 'text-chart-4', bg: 'bg-chart-4/20', stroke: 'var(--color-chart-4)' },
  },
  {
    hex: '#f59e0b',
    name: 'Amber',
    tailwind: { text: 'text-chart-2', bg: 'bg-chart-2/20', stroke: 'var(--color-chart-2)' },
  },
] as const;

// 12 group icons for the icon picker (BEC-100)
export const GROUP_ICONS = [
  { value: 'folder', label: 'Folder', icon: <Folder className="size-4" /> },
  { value: 'zap', label: 'Zap', icon: <Zap className="size-4" /> },
  { value: 'globe', label: 'Globe', icon: <Globe className="size-4" /> },
  { value: 'server', label: 'Server', icon: <Server className="size-4" /> },
  { value: 'database', label: 'Database', icon: <Database className="size-4" /> },
  { value: 'cpu', label: 'CPU', icon: <Cpu className="size-4" /> },
  { value: 'cloud', label: 'Cloud', icon: <Cloud className="size-4" /> },
  { value: 'home', label: 'Home', icon: <Home className="size-4" /> },
  { value: 'bell', label: 'Bell', icon: <Bell className="size-4" /> },
  { value: 'clock', label: 'Clock', icon: <Clock className="size-4" /> },
  { value: 'heart', label: 'Heart', icon: <Heart className="size-4" /> },
  { value: 'star', label: 'Star', icon: <Star className="size-4" /> },
] as const;

export const TIME_RANGES = [
  '1h',
  '6h',
  '12h',
  '24h',
  '7d',
  '30d',
  '90d',
  '6m',
  '1y',
  'custom',
] as const;
export type TimeRange = (typeof TIME_RANGES)[number];

// Valid intervals: 1m, 5m, 15m, 30m, 1h, 6h, 12h, 1d, 7d, 30d
export const TIME_RANGE_TO_INTERVAL: Record<Exclude<TimeRange, 'custom'>, string> = {
  '1h': '5m', // 12 buckets
  '6h': '30m', // 12 buckets
  '12h': '1h', // 12 buckets
  '24h': '1h', // 24 buckets
  '7d': '1d', // 7 buckets
  '30d': '1d', // 30 buckets
  '90d': '7d', // ~13 buckets
  '6m': '7d', // ~26 buckets
  '1y': '30d', // 12 buckets
};

export const STATS_INTERVALS = [
  '1m',
  '5m',
  '15m',
  '30m',
  '1h',
  '6h',
  '12h',
  '1d',
  '7d',
  '30d',
] as const;

export type StatsInterval = (typeof STATS_INTERVALS)[number];

const INTERVAL_SECONDS: Record<StatsInterval, number> = {
  '1m': 60,
  '5m': 300,
  '15m': 900,
  '30m': 1800,
  '1h': 3600,
  '6h': 21600,
  '12h': 43200,
  '1d': 86400,
  '7d': 604800,
  '30d': 2592000,
};

/** Bucket width in milliseconds, for chart axis construction. */
export const INTERVAL_MS: Record<StatsInterval, number> = {
  '1m': 60_000,
  '5m': 300_000,
  '15m': 900_000,
  '30m': 1_800_000,
  '1h': 3_600_000,
  '6h': 21_600_000,
  '12h': 43_200_000,
  '1d': 86_400_000,
  '7d': 604_800_000,
  '30d': 2_592_000_000,
};

// Smallest interval that keeps a range under ~200 buckets per trigger.
const MIN_INTERVAL_BY_RANGE: Record<Exclude<TimeRange, 'custom'>, StatsInterval> = {
  '1h': '1m',
  '6h': '5m',
  '12h': '15m',
  '24h': '30m',
  '7d': '1h',
  '30d': '6h',
  '90d': '1d',
  '6m': '1d',
  '1y': '7d',
};

/** Smallest safe stats interval for a range, mirroring `calculateCustomInterval`. */
export function minIntervalForRange(
  timeRange: TimeRange,
  customRange?: CustomDateRange | null,
): StatsInterval {
  if (timeRange === 'custom') {
    if (!customRange) return '1h';
    return calculateCustomInterval(customRange.from, customRange.to) as StatsInterval;
  }
  return MIN_INTERVAL_BY_RANGE[timeRange];
}

/** Intervals at or above the range minimum, so the bucket count stays bounded. */
export function allowedIntervals(minInterval: StatsInterval): StatsInterval[] {
  const minimum = INTERVAL_SECONDS[minInterval];
  return STATS_INTERVALS.filter((interval) => INTERVAL_SECONDS[interval] >= minimum);
}

/** Clamps a requested interval to the range minimum. */
export function resolveInterval(requested: string, minInterval: StatsInterval): StatsInterval {
  if (
    (STATS_INTERVALS as readonly string[]).includes(requested) &&
    INTERVAL_SECONDS[requested as StatsInterval] >= INTERVAL_SECONDS[minInterval]
  ) {
    return requested as StatsInterval;
  }
  return minInterval;
}

// Backend only supports hours (h) in relative time format, not days (d)
export const TIME_RANGE_TO_FROM: Record<Exclude<TimeRange, 'custom'>, string> = {
  '1h': 'now-1h',
  '6h': 'now-6h',
  '12h': 'now-12h',
  '24h': 'now-24h',
  '7d': 'now-168h', // 7 × 24 = 168
  '30d': 'now-720h', // 30 × 24 = 720
  '90d': 'now-2160h', // 90 × 24 = 2160
  '6m': 'now-4380h', // ~6 × 30 × 24 = 4320h
  '1y': 'now-8760h', // 365 × 24 = 8760h
};

// Same windows as `TIME_RANGE_TO_FROM`, in milliseconds, for client-side axes.
export const TIME_RANGE_TO_MS: Record<Exclude<TimeRange, 'custom'>, number> = {
  '1h': 3_600_000,
  '6h': 21_600_000,
  '12h': 43_200_000,
  '24h': 86_400_000,
  '7d': 604_800_000,
  '30d': 2_592_000_000,
  '90d': 7_776_000_000,
  '6m': 15_768_000_000,
  '1y': 31_536_000_000,
};

// Group time ranges for dropdown organization
export const TIME_RANGE_GROUPS = {
  short: ['1h', '6h', '12h', '24h'] as const,
  medium: ['7d', '30d', '90d'] as const,
  long: ['6m', '1y'] as const,
};

// Chart types
export const CHART_TYPES = ['bar', 'line', 'area'] as const;
export type ChartType = (typeof CHART_TYPES)[number];

// Event mode configuration
export const EVENT_MODES = [
  { value: 'click' as const, icon: <MousePointerClick className="size-4" /> },
  { value: 'batch' as const, icon: <Layers className="size-4" /> },
  { value: 'both' as const, icon: <Zap className="size-4" /> },
];

export const MAX_BATCH_SIZE_MIN = 1;
export const MAX_BATCH_SIZE_MAX = 100;
