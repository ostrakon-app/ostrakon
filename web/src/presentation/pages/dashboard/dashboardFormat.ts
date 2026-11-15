import type { TFunction } from 'i18next';
import type { TriggerWithStats } from '../../../domain/entities/Trigger';

// Account-owned triggers are the default, so only surface a badge when the
// owner is something else (organization or system).
export const hasNonAccountOwner = (trigger: TriggerWithStats): boolean =>
  trigger.ownerType === 'tenant' || trigger.ownerType === 'system';

export function formatClock(iso: string, locale: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit' }).format(date);
}

export function formatLastSeen(iso: string | null, t: TFunction, locale: string): string {
  if (!iso) return t('table.noLast');
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return t('table.noLast');

  const minutes = Math.floor((Date.now() - date.getTime()) / 60_000);
  if (minutes < 1) return t('table.justNow');
  if (minutes < 60) return t('table.minutesAgo', { value: minutes });

  const hours = Math.floor(minutes / 60);
  if (hours < 24) return t('table.hoursAgo', { value: hours });

  return formatClock(iso, locale);
}
