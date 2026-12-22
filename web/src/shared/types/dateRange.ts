export interface CustomDateRange {
  from: Date;
  to: Date;
}

export function calculateCustomInterval(from: Date, to: Date): string {
  const diffMs = to.getTime() - from.getTime();
  const diffHours = diffMs / (1000 * 60 * 60);
  const diffDays = diffHours / 24;

  // Choose interval based on range duration to get ~12-30 buckets
  if (diffHours <= 2) return '5m';
  if (diffHours <= 6) return '15m';
  if (diffHours <= 12) return '30m';
  if (diffHours <= 48) return '1h';
  if (diffDays <= 14) return '6h';
  if (diffDays <= 60) return '1d';
  if (diffDays <= 180) return '7d';
  return '30d';
}

export function formatDateForApi(date: Date): string {
  return date.toISOString();
}

const pad = (value: number): string => String(value).padStart(2, '0');

/** `YYYY-MM-DD` of the local calendar day, the one `parseDateFromInput` reads back. */
export function formatDateForInput(date: Date): string {
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

export function parseDateFromInput(dateString: string): Date {
  return new Date(dateString + 'T00:00:00');
}
