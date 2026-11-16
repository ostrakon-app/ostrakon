import { AlertTriangle } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from './Button';
import { Modal } from './Modal';

interface ConfirmDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  consequence: string;
  confirmLabel?: string;
  cancelLabel?: string;
  onConfirm: () => void;
  isLoading?: boolean;
  confirmDisabled?: boolean;
  children?: React.ReactNode;
}

export const ConfirmDialog: React.FC<ConfirmDialogProps> = ({
  open,
  onOpenChange,
  title,
  consequence,
  confirmLabel,
  cancelLabel,
  onConfirm,
  isLoading = false,
  confirmDisabled = false,
  children,
}) => {
  const { t } = useTranslation('common');

  return (
    <Modal open={open} onOpenChange={onOpenChange} title={title} hideCloseButton>
      <div className="flex items-start gap-4">
        <div className="flex size-11 shrink-0 items-center justify-center rounded-full bg-error/10 text-error">
          <AlertTriangle className="h-6 w-6" />
        </div>
        <p className="text-sm leading-relaxed text-text-secondary">{consequence}</p>
      </div>
      {children}
      <div className="mt-6 flex items-center justify-end gap-3">
        <Button variant="ghost" onClick={() => onOpenChange(false)}>
          {cancelLabel ?? t('actions.cancel')}
        </Button>
        <Button variant="destructive" onClick={onConfirm} isLoading={isLoading} disabled={confirmDisabled}>
          {confirmLabel ?? t('actions.delete')}
        </Button>
      </div>
    </Modal>
  );
};
