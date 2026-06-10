import { AlertTriangle, AlertCircle, HelpCircle } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { useConfirmStore } from '../../../stores/confirmStore';
import { Button } from '../Button';

export const ConfirmModal: React.FC = () => {
  const { t } = useTranslation('common');
  const { isOpen, options, onConfirm, onCancel } = useConfirmStore();

  if (!isOpen || !options) return null;

  const variantStyles = {
    danger: {
      icon: <AlertTriangle className="w-7 h-7" />,
      iconBg: 'bg-red-500/10',
      iconColor: 'text-red-500',
      confirmVariant: 'danger' as const,
    },
    warning: {
      icon: <AlertCircle className="w-7 h-7" />,
      iconBg: 'bg-amber-500/10',
      iconColor: 'text-amber-500',
      confirmVariant: 'primary' as const,
    },
    info: {
      icon: <HelpCircle className="w-7 h-7" />,
      iconBg: 'bg-primary/10',
      iconColor: 'text-primary',
      confirmVariant: 'primary' as const,
    },
  };

  const variant = variantStyles[options.variant || 'danger'];

  return (
    <div className="fixed inset-0 z-50 flex flex-col justify-end sm:justify-center bg-black/80 backdrop-blur-sm p-0 sm:p-4">
      <div className="flex flex-col w-full sm:max-w-md mx-auto bg-surface rounded-t-xl sm:rounded-xl border border-border shadow-2xl overflow-hidden">
        {/* Content */}
        <div className="p-6 space-y-4">
          <div className={`flex items-center justify-center size-14 mx-auto rounded-full ${variant.iconBg} ${variant.iconColor}`}>
            {variant.icon}
          </div>

          <div className="text-center">
            <p className="text-text-primary font-semibold text-lg mb-2">{options.title}</p>
            <p className="text-text-secondary text-sm">{options.message}</p>
          </div>
        </div>

        {/* Footer */}
        <div className="grid grid-cols-2 gap-4 p-4 border-t border-border bg-surface">
          <Button variant="ghost" onClick={onCancel || undefined}>
            {options.cancelText || t('actions.cancel')}
          </Button>
          <Button variant={variant.confirmVariant} onClick={onConfirm || undefined}>
            {options.confirmText || t('actions.confirm')}
          </Button>
        </div>
      </div>
    </div>
  );
};
