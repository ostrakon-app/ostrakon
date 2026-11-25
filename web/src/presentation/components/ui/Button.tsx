import { Loader2 } from 'lucide-react';
import React from 'react';

interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: 'primary' | 'secondary' | 'danger' | 'destructive' | 'ghost' | 'outline';
  size?: 'sm' | 'md';
  fullWidth?: boolean;
  icon?: React.ReactNode;
  isLoading?: boolean;
}

export const Button: React.FC<ButtonProps> = ({
  children,
  variant = 'primary',
  size = 'md',
  fullWidth = false,
  icon,
  className = '',
  isLoading = false,
  ...props
}) => {
  const baseStyles = "flex items-center justify-center gap-2 rounded-md font-medium transition-all active:scale-95 disabled:opacity-50 disabled:pointer-events-none focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary";

  const sizes = {
    md: "py-2 px-3 text-sm",
    sm: "px-2.5 py-1.5 text-xs",
  };

  const variants = {
    primary: "bg-primary text-primary-fg hover:bg-primary-hover",
    secondary: "bg-surface-elevated text-text-primary hover:bg-surface-hover",
    danger: "bg-error/20 text-error hover:bg-error/30",
    destructive: "bg-error text-error-fg hover:bg-error/90",
    ghost: "bg-transparent text-text-secondary hover:bg-surface-hover",
    outline: "border border-border bg-surface-elevated text-text-primary hover:bg-surface-hover"
  };

  const widthClass = fullWidth ? "w-full" : "";

  return (
    <button
      className={`${baseStyles} ${sizes[size]} ${variants[variant]} ${widthClass} ${className}`}
      {...props}
    >
      {isLoading && <Loader2 className="w-4 h-4 animate-spin" />}
      {!isLoading && icon && icon}
      <span>{children}</span>
    </button>
  );
};
