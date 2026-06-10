import { useDateFormatStore, type DateFormat } from '@/presentation/stores/dateFormatStore';

const LOCALE = 'fr-FR';

const rtf = new Intl.RelativeTimeFormat(LOCALE, { numeric: 'auto' });

const DIVISIONS: { amount: number; name: Intl.RelativeTimeFormatUnit }[] = [
  { amount: 60, name: 'seconds' },
  { amount: 60, name: 'minutes' },
  { amount: 24, name: 'hours' },
  { amount: 7, name: 'days' },
  { amount: 4.34524, name: 'weeks' },
  { amount: 12, name: 'months' },
  { amount: Number.POSITIVE_INFINITY, name: 'years' },
];

function formatRelative(date: Date): string {
  let duration = (date.getTime() - Date.now()) / 1000;

  for (const division of DIVISIONS) {
    if (Math.abs(duration) < division.amount) {
      return rtf.format(Math.round(duration), division.name);
    }
    duration /= division.amount;
  }

  return rtf.format(Math.round(duration), 'years');
}

function formatAbsolute(date: Date): string {
  return date.toLocaleDateString(LOCALE, {
    day: 'numeric',
    month: 'long',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function formatISO(date: Date): string {
  return date.toISOString();
}

export function formatDate(input: string | Date, format: DateFormat): string {
  const date = typeof input === 'string' ? new Date(input) : input;

  if (isNaN(date.getTime())) {
    return String(input);
  }

  switch (format) {
    case 'relative':
      return formatRelative(date);
    case 'absolute':
      return formatAbsolute(date);
    case 'iso':
      return formatISO(date);
    default:
      return formatRelative(date);
  }
}

export function useDateFormatter() {
  const dateFormat = useDateFormatStore((state) => state.dateFormat);

  return {
    format: (input: string | Date) => formatDate(input, dateFormat),
    dateFormat,
  };
}
