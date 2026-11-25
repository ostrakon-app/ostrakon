import React, { useId } from 'react';
import { useTranslation } from 'react-i18next';

interface LogoProps {
  className?: string;
  'aria-hidden'?: boolean;
}

/**
 * Ostrakon brand mark: a shard with four strokes and a slash engraved in it
 * (docs/brand). The shard inherits `currentColor`, so the caller picks the
 * colour with a text-* token (`text-primary`). The engraving is a mask, a real
 * hole, so the mark sits on any surface.
 *
 * Labelled "Ostrakon" by default; pass `aria-hidden` when the brand name is
 * already written next to it.
 */
export const Logo: React.FC<LogoProps> = ({ className = 'size-6', 'aria-hidden': ariaHidden }) => {
  const { t } = useTranslation('common');
  const maskId = useId();

  return (
    <svg
      viewBox="0 0 64 64"
      className={className}
      role={ariaHidden ? undefined : 'img'}
      aria-label={ariaHidden ? undefined : t('brand')}
      aria-hidden={ariaHidden ? true : undefined}
      focusable="false"
    >
      <mask id={maskId}>
        <rect width="64" height="64" fill="#fff" />
        <path
          d="M22 21v22M29 21v22M36 21v22M43 21v22M15 38L50 25"
          fill="none"
          stroke="#000"
          strokeWidth="4"
          strokeLinecap="round"
        />
      </mask>
      <polygon
        points="9,12 38,2 58,15 62,41 44,62 13,59 2,33"
        fill="currentColor"
        mask={`url(#${maskId})`}
      />
    </svg>
  );
};
