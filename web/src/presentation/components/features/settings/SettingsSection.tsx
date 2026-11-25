import React from 'react';

interface SettingsSectionProps {
  title: string;
  description?: string;
  variant?: 'default' | 'danger';
  children: React.ReactNode;
}

export const SettingsSection: React.FC<SettingsSectionProps> = ({
  title,
  description,
  variant = 'default',
  children,
}) => {
  const isDanger = variant === 'danger';

  return (
    <section>
      <h2
        className={`text-xs font-medium uppercase tracking-widest mb-3 px-1 ${
          isDanger ? 'text-error' : 'text-text-secondary'
        }`}
      >
        {title}
      </h2>
      <div
        className={`flex flex-col rounded-lg border p-4 ${
          isDanger
            ? 'border-error/30 bg-error/5'
            : 'bg-surface border-border'
        }`}
      >
        {description && (
          <p className={`text-sm mb-4 ${isDanger ? 'text-error/80' : 'text-text-secondary'}`}>
            {description}
          </p>
        )}
        {children}
      </div>
    </section>
  );
};
