import React from 'react';
import { useTranslation } from 'react-i18next';
import { TriggerEvent } from '../../../domain/entities/Event';

interface EventRowProps {
  event: TriggerEvent;
  isNew?: boolean;
}

export const EventRow: React.FC<EventRowProps> = ({ event, isNew = false }) => {
  const { t, i18n } = useTranslation('common');
  const customMetadata: Record<string, unknown> = {};
  let sourceIp: string | undefined;

  if (event.metadata) {
    for (const [key, value] of Object.entries(event.metadata)) {
      if (key === '_source_ip') sourceIp = String(value);
      else if (!key.startsWith('_')) customMetadata[key] = value;
    }
  }

  const hasCustomMetadata = Object.keys(customMetadata).length > 0;
  const metaSummary = hasCustomMetadata
    ? Object.entries(customMetadata).slice(0, 3).map(([k, v]) => `${k}: ${String(v)}`).join(' · ')
    : sourceIp ? `IP: ${sourceIp}` : null;

  const timeStr = event.time ? new Date(event.time).toLocaleTimeString(i18n.language) : '';

  return (
    <div className={`flex items-center gap-4 py-3 border-b border-border last:border-0 ${isNew ? 'animate-pulse' : ''}`}>
      <span className="shrink-0 font-mono text-xs px-2 py-0.5 rounded-full bg-surface-hover text-text-secondary">
        {t('eventRow.event')}
      </span>
      <span className="flex-1 text-text-secondary text-xs font-mono truncate min-w-0">
        {metaSummary ?? <span className="italic">{t('eventRow.noMetadata')}</span>}
      </span>
      <span className="text-text-secondary text-xs whitespace-nowrap shrink-0">
        {timeStr}
      </span>
    </div>
  );
};
