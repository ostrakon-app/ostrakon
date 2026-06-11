import React from 'react';
import { Toaster } from 'sonner';

export const ToastProvider: React.FC = () => {
  return (
    <Toaster
      position="bottom-right"
      expand={false}
      richColors
      closeButton
      duration={4000}
      toastOptions={{
        className: 'font-display',
        style: {
          background: 'var(--color-surface)',
          border: '1px solid var(--color-border)',
          color: 'var(--color-text-primary)',
        },
      }}
    />
  );
};
