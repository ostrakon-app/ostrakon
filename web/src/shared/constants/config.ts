import { MousePointerClick, Layers, Zap } from 'lucide-react';
import React from 'react';

export const API_CONFIG = {
  BASE_URL: import.meta.env.VITE_API_BASE_URL || '/api/v1',
} as const;

export const AVAILABLE_COLORS = [
  { hex: '#ef4444', name: 'Red', tailwind: { text: 'text-red-400', bg: 'bg-red-500/20', stroke: '#f87171' } },
  { hex: '#3b82f6', name: 'Blue', tailwind: { text: 'text-blue-400', bg: 'bg-blue-500/20', stroke: '#60a5fa' } },
  { hex: '#22c55e', name: 'Green', tailwind: { text: 'text-green-400', bg: 'bg-green-500/20', stroke: '#4ade80' } },
  { hex: '#a855f7', name: 'Purple', tailwind: { text: 'text-purple-400', bg: 'bg-purple-500/20', stroke: '#c084fc' } },
  { hex: '#f59e0b', name: 'Amber', tailwind: { text: 'text-amber-400', bg: 'bg-amber-500/20', stroke: '#fbbf24' } },
] as const;

export const TIME_RANGES = ['1h', '6h', '12h', '24h', '7d', '30d', '90d', '6m', '1y', 'custom'] as const;
export type TimeRange = (typeof TIME_RANGES)[number];

// Valid intervals: 1m, 5m, 15m, 30m, 1h, 6h, 12h, 1d, 7d, 30d
export const TIME_RANGE_TO_INTERVAL: Record<Exclude<TimeRange, 'custom'>, string> = {
  '1h': '5m',   // 12 buckets
  '6h': '30m',  // 12 buckets
  '12h': '1h',  // 12 buckets
  '24h': '1h',  // 24 buckets
  '7d': '1d',   // 7 buckets
  '30d': '1d',  // 30 buckets
  '90d': '7d',  // ~13 buckets
  '6m': '7d',   // ~26 buckets
  '1y': '30d',  // 12 buckets
};

// Backend only supports hours (h) in relative time format, not days (d)
export const TIME_RANGE_TO_FROM: Record<Exclude<TimeRange, 'custom'>, string> = {
  '1h': 'now-1h',
  '6h': 'now-6h',
  '12h': 'now-12h',
  '24h': 'now-24h',
  '7d': 'now-168h',   // 7 × 24 = 168
  '30d': 'now-720h',  // 30 × 24 = 720
  '90d': 'now-2160h', // 90 × 24 = 2160
  '6m': 'now-4380h',  // ~6 × 30 × 24 = 4320h
  '1y': 'now-8760h',  // 365 × 24 = 8760h
};

// Group time ranges for dropdown organization
export const TIME_RANGE_GROUPS = {
  short: ['1h', '6h', '12h', '24h'] as const,
  medium: ['7d', '30d', '90d'] as const,
  long: ['6m', '1y'] as const,
};

// Chart types
export const CHART_TYPES = ['bar', 'line'] as const;
export type ChartType = (typeof CHART_TYPES)[number];

// Event mode configuration
export const EVENT_MODES = [
  { value: 'click' as const, icon: React.createElement(MousePointerClick, { className: 'w-4 h-4' }) },
  { value: 'batch' as const, icon: React.createElement(Layers, { className: 'w-4 h-4' }) },
  { value: 'both' as const, icon: React.createElement(Zap, { className: 'w-4 h-4' }) },
];

export const MAX_BATCH_SIZE_MIN = 1;
export const MAX_BATCH_SIZE_MAX = 100;
