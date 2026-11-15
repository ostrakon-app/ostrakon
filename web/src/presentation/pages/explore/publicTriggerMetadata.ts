import type { EventMetadata } from '../../../domain/entities/Event';

/**
 * Public events never expose IPs or system metadata. Keys prefixed with `_`
 * (`_source_ip`, `_user_agent`, `_geo_*`, `_timestamp`) are internal and are
 * dropped before rendering the summary.
 */
export const summarizeEventMetadata = (metadata: EventMetadata): string => {
  const entries = Object.entries(metadata).filter(([key]) => !key.startsWith('_'));

  if (entries.length === 0) return '—';

  return entries
    .map(([key, value]) => {
      const rendered = typeof value === 'object' && value !== null ? JSON.stringify(value) : String(value);
      return `${key}=${rendered}`;
    })
    .join(' · ');
};
