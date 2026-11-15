import React from 'react';

interface LogoProps {
  className?: string;
  'aria-hidden'?: boolean;
}

/**
 * BeCounted brand mark: a 3x3 grid of dots inside a rounded square, the
 * bottom-centre dot in the live accent. The square inherits `currentColor`
 * so the caller controls the brand colour with a text-* token.
 */
export const Logo: React.FC<LogoProps> = ({ className = 'size-6', 'aria-hidden': ariaHidden }) => (
  <svg
    viewBox="0 0 32 32"
    className={className}
    aria-hidden={ariaHidden ?? true}
    focusable="false"
  >
    <rect width="32" height="32" rx="8" fill="currentColor" />
    <circle cx="9.5" cy="9.5" r="2.3" fill="var(--color-primary-fg)" />
    <circle cx="16" cy="9.5" r="2.3" fill="var(--color-primary-fg)" />
    <circle cx="22.5" cy="9.5" r="2.3" fill="var(--color-primary-fg)" />
    <circle cx="9.5" cy="16" r="2.3" fill="var(--color-primary-fg)" />
    <circle cx="16" cy="16" r="2.3" fill="var(--color-primary-fg)" />
    <circle cx="22.5" cy="16" r="2.3" fill="var(--color-primary-fg)" />
    <circle cx="9.5" cy="22.5" r="2.3" fill="var(--color-primary-fg)" />
    <circle cx="16" cy="22.5" r="2.3" fill="var(--color-accent-live)" />
  </svg>
);
