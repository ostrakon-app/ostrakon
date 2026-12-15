import { useTranslation } from 'react-i18next';
import { useDateFormatStore, type DateFormat } from '@/presentation/stores/dateFormatStore';
import i18n from '@/shared/i18n';

const DIVISIONS: { amount: number; name: Intl.RelativeTimeFormatUnit }[] = [
  { amount: 60, name: 'seconds' },
  { amount: 60, name: 'minutes' },
  { amount: 24, name: 'hours' },
  { amount: 7, name: 'days' },
  { amount: 4.34524, name: 'weeks' },
  { amount: 12, name: 'months' },
  { amount: Number.POSITIVE_INFINITY, name: 'years' },
];

function formatRelative(date: Date, locale: string): string {
  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });
  let duration = (date.getTime() - Date.now()) / 1000;

  for (const division of DIVISIONS) {
    if (Math.abs(duration) < division.amount) {
      return rtf.format(Math.round(duration), division.name);
    }
    duration /= division.amount;
  }

  return rtf.format(Math.round(duration), 'years');
}

function formatAbsolute(date: Date, locale: string): string {
  return date.toLocaleDateString(locale, {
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

// `locale` defaults to the app language (i18n), never the browser's.
export function formatDate(
  input: string | Date,
  format: DateFormat,
  locale: string = i18n.language,
): string {
  const date = typeof input === 'string' ? new Date(input) : input;

  if (isNaN(date.getTime())) {
    return String(input);
  }

  switch (format) {
    case 'relative':
      return formatRelative(date, locale);
    case 'absolute':
      return formatAbsolute(date, locale);
    case 'iso':
      return formatISO(date);
    default:
      return formatRelative(date, locale);
  }
}

export function useDateFormatter() {
  const dateFormat = useDateFormatStore((state) => state.dateFormat);
  // Subscribes to the language so dates re-render when it changes.
  const { i18n: i18nInstance } = useTranslation();

  return {
    format: (input: string | Date) => formatDate(input, dateFormat, i18nInstance.language),
    dateFormat,
  };
}
