import React from 'react';
import { useTranslation } from 'react-i18next';
import type { PaneWindow } from '@/domain/entities/Pane';
import { PaneChart } from '@/presentation/components/features/PaneChart';
import { usePublicTriggerPanes } from '@/presentation/hooks/usePublicTriggers';

interface PublicPanesProps {
  triggerId: string;
  color: string;
  /** Window of the page; a pane with its own range keeps it. */
  pageWindow: PaneWindow;
}

/**
 * The public panes of a public trigger, read-only, in the owner's order and widths.
 * Renders nothing while loading or when there is none; a failure (429 included)
 * leaves a single note and never touches the rest of the page.
 */
export const PublicPanes: React.FC<PublicPanesProps> = ({ triggerId, color, pageWindow }) => {
  const { t } = useTranslation('common');
  const { data: panes, error, isError } = usePublicTriggerPanes(triggerId);

  if (isError) {
    const rateLimited = (error as { status?: number } | null)?.status === 429;
    return (
      <p role="status" className="text-xs text-text-secondary">
        {rateLimited ? t('explore.panesRateLimited') : t('explore.panesError')}
      </p>
    );
  }
  if (!panes || panes.length === 0) return null;

  return (
    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2" data-testid="public-panes">
      <p className="text-xs text-text-secondary sm:col-span-2">{t('explore.panesWindowHint')}</p>
      {panes.map((pane) => (
        <section
          key={pane.id}
          className={`flex min-w-0 flex-col gap-3 rounded-lg border border-border bg-surface p-4${
            pane.width === 'full' ? ' sm:col-span-2' : ''
          }`}
          data-width={pane.width}
        >
          <h2 className="truncate text-sm font-semibold text-text-primary">{pane.name}</h2>
          <PaneChart
            config={pane.config}
            color={color}
            pageWindow={pageWindow}
            source={{ type: 'public', paneId: pane.id, triggerId }}
          />
        </section>
      ))}
    </div>
  );
};
