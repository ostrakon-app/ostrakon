import * as Dialog from '@radix-ui/react-dialog';
import { X } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';

interface ModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: React.ReactNode;
  icon?: React.ReactNode;
  description?: React.ReactNode;
  children?: React.ReactNode;
  footer?: React.ReactNode;
  hideCloseButton?: boolean;
  className?: string;
  /** Replaces the default body padding, e.g. `p-0` for edge-to-edge layouts. */
  bodyClassName?: string;
}

export const Modal: React.FC<ModalProps> = ({
  open,
  onOpenChange,
  title,
  icon,
  description,
  children,
  footer,
  hideCloseButton = false,
  className = '',
  bodyClassName = 'p-[18px]',
}) => {
  const { t } = useTranslation('common');

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-background/70" />
        <Dialog.Content
          className={`fixed left-1/2 top-1/2 z-50 w-[calc(100vw-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 rounded-xl border border-border-strong bg-surface-elevated outline-none ${className}`}
        >
          <div className="flex items-start justify-between gap-4 border-b border-border px-[18px] py-3.5">
            <div className="min-w-0">
              <Dialog.Title className="flex items-center gap-2 text-lg font-bold text-text-primary">
                {icon}
                {title}
              </Dialog.Title>
              {description && (
                <Dialog.Description className="mt-1 text-sm text-text-secondary">
                  {description}
                </Dialog.Description>
              )}
            </div>
            {!hideCloseButton && (
              <Dialog.Close
                aria-label={t('actions.close')}
                className="rounded-sm p-1 text-text-secondary outline-none transition-colors hover:bg-surface-hover hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary"
              >
                <X className="h-5 w-5" />
              </Dialog.Close>
            )}
          </div>
          <div className={bodyClassName}>{children}</div>
          {footer && (
            <div className="flex items-center justify-end gap-2 border-t border-border px-[18px] py-3">
              {footer}
            </div>
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
};
