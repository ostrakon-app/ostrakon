import { Loader2 } from 'lucide-react';
import React from 'react';

interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: 'primary' | 'secondary' | 'danger' | 'destructive' | 'ghost' | 'outline';
  fullWidth?: boolean;
  icon?: React.ReactNode;
  isLoading?: boolean;
}

export const Button: React.FC<ButtonProps> = ({
  children,
  variant = 'primary',
  fullWidth = false,
  icon,
  className = '',
  isLoading = false,
  ...props
}) => {
  const baseStyles = "flex items-center justify-center gap-2 rounded-lg py-2.5 px-4 text-base font-semibold transition-all active:scale-95 disabled:opacity-50 disabled:pointer-events-none focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary";

  const variants = {
    primary: "bg-primary text-text-primary hover:bg-primary-hover",
    secondary: "bg-surface-hover text-text-primary hover:bg-surface-hover/80",
    danger: "bg-error/20 text-error hover:bg-error/30",
    destructive: "bg-error text-white hover:bg-error/90",
    ghost: "bg-transparent text-text-secondary hover:bg-surface-hover",
    outline: "border border-border bg-surface text-text-primary hover:bg-surface-hover"
  };

  const widthClass = fullWidth ? "w-full" : "";

  return (
    <button
      className={`${baseStyles} ${variants[variant]} ${widthClass} ${className}`}
      {...props}
    >
      {isLoading && <Loader2 className="w-5 h-5 animate-spin" />}
      {!isLoading && icon && icon}
      <span>{children}</span>
    </button>
  );
};
