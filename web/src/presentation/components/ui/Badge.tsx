import React from 'react';

type BadgeVariant = 'neutral' | 'primary' | 'success' | 'error' | 'warning' | 'info';

interface BadgeProps {
  variant?: BadgeVariant;
  icon?: React.ReactNode;
  children: React.ReactNode;
  title?: string;
  className?: string;
}

const variantStyles: Record<BadgeVariant, string> = {
  neutral: 'border-border text-text-secondary',
  primary: 'border-primary/40 text-primary-text',
  success: 'border-success/40 text-success',
  error: 'border-error/40 text-error',
  warning: 'border-warning/40 text-warning',
  info: 'border-info/40 text-info',
};

export const Badge: React.FC<BadgeProps> = ({
  variant = 'neutral',
  icon,
  children,
  title,
  className = '',
}) => (
  <span
    title={title}
    className={`inline-flex items-center gap-1 whitespace-nowrap rounded-full border px-2 py-px text-xs font-semibold ${variantStyles[variant]} ${className}`}
  >
    {icon}
    {children}
  </span>
);
