import React from 'react';

interface EmptyStateProps {
  title: string;
  description?: string;
  action?: React.ReactNode;
  icon?: React.ReactNode;
}

export const EmptyState: React.FC<EmptyStateProps> = ({ title, description, action, icon }) => {
  return (
    <div className="flex flex-col items-center gap-4 py-16 text-center">
      {icon && <div className="text-text-secondary">{icon}</div>}
      <p className="text-text-primary font-semibold text-lg">{title}</p>
      {description && (
        <p className="text-text-secondary text-sm max-w-sm leading-relaxed">{description}</p>
      )}
      {action && <div className="mt-2">{action}</div>}
    </div>
  );
};
