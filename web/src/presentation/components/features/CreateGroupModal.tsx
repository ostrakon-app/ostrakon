import { X } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { Group } from '../../../domain/entities/Group';
import { AVAILABLE_COLORS } from '../../../shared/constants/config';
import { useCreateGroup } from '../../hooks/useGroups';
import { Button } from '../ui/Button';

interface CreateGroupModalProps {
  isOpen: boolean;
  onClose: () => void;
  onSuccess?: (group: Group) => void;
}

const DEFAULT_COLOR = AVAILABLE_COLORS[0].hex;
const DEFAULT_ICON = 'folder';

export const CreateGroupModal: React.FC<CreateGroupModalProps> = ({
  isOpen,
  onClose,
  onSuccess,
}) => {
  const { t } = useTranslation('triggers');
  const createMutation = useCreateGroup();

  const [name, setName] = useState('');
  const [color, setColor] = useState<string>(DEFAULT_COLOR);
  const [icon, setIcon] = useState(DEFAULT_ICON);

  // Reset form when modal opens
  useEffect(() => {
    if (isOpen) {
      setName('');
      setColor(DEFAULT_COLOR);
      setIcon(DEFAULT_ICON);
    }
  }, [isOpen]);

  useEffect(() => {
    if (!isOpen) return;

    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };

    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [isOpen, onClose]);

  if (!isOpen) return null;

  const canSubmit = name.trim().length > 0 && !createMutation.isPending;

  const handleSubmit = async () => {
    if (!canSubmit) return;
    try {
      const group = await createMutation.mutateAsync({
        name: name.trim(),
        color,
        icon: icon.trim() || DEFAULT_ICON,
      });
      toast.success(t('groups.create.success'));
      onSuccess?.(group);
      onClose();
    } catch {
      toast.error(t('groups.create.error'));
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex flex-col justify-end sm:justify-center bg-black/80 backdrop-blur-sm p-0 sm:p-4"
      onClick={onClose}
    >
      <div
        className="flex flex-col w-full sm:max-w-md mx-auto bg-surface rounded-t-2xl sm:rounded-2xl border border-border shadow-2xl overflow-hidden max-h-[95vh]"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-modal="true"
      >
        {/* Header */}
        <div className="flex items-center gap-3 p-4 border-b border-border bg-background/60 backdrop-blur">
          <button
            onClick={onClose}
            className="flex items-center justify-center size-10 text-text-secondary hover:text-text-primary shrink-0 rounded-full hover:bg-white/10"
          >
            <X className="w-6 h-6" />
          </button>
          <h2 className="text-text-primary text-lg font-bold leading-tight text-center flex-1 -ml-9 pointer-events-none">
            {t('groups.create.title')}
          </h2>
        </div>

        {/* Content */}
        <div className="flex-1 overflow-y-auto p-6 space-y-6 bg-gradient-to-b from-surface-hover/50 via-transparent to-transparent">
          {/* Name */}
          <label className="flex flex-col">
            <p className="text-text-secondary text-sm font-medium leading-normal pb-2">
              {t('groups.create.name')}
            </p>
            <input
              className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-12 placeholder:text-text-muted px-4 text-base"
              placeholder={t('groups.create.namePlaceholder')}
              autoFocus
              value={name}
              onChange={(e) => setName(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && handleSubmit()}
            />
          </label>

          {/* Color */}
          <div>
            <p className="text-text-secondary text-sm font-normal leading-normal pb-3">
              {t('groups.create.color')}
            </p>
            <div className="flex flex-wrap gap-4">
              {AVAILABLE_COLORS.map((c) => (
                <label key={c.hex} className="size-10 rounded-full cursor-pointer relative group">
                  <input
                    className="peer sr-only"
                    name="group-color"
                    type="radio"
                    value={c.hex}
                    checked={color === c.hex}
                    onChange={() => setColor(c.hex)}
                  />
                  <div
                    className="absolute inset-0 rounded-full ring-2 ring-transparent ring-offset-2 ring-offset-surface peer-checked:ring-primary transition-all"
                    style={{ backgroundColor: c.hex }}
                  />
                </label>
              ))}
            </div>
          </div>

          {/* Icon */}
          <label className="flex flex-col">
            <p className="text-text-secondary text-sm font-medium leading-normal pb-2">
              {t('groups.create.icon')}
            </p>
            <input
              className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-12 placeholder:text-text-muted px-4 text-base"
              placeholder={t('groups.create.iconPlaceholder')}
              value={icon}
              onChange={(e) => setIcon(e.target.value)}
            />
          </label>
        </div>

        {/* Footer */}
        <div className="grid grid-cols-2 gap-4 p-4 border-t border-border bg-surface">
          <Button variant="ghost" onClick={onClose}>
            {t('groups.create.cancel')}
          </Button>
          <Button
            variant="primary"
            onClick={handleSubmit}
            isLoading={createMutation.isPending}
            disabled={!canSubmit}
          >
            {t('groups.create.submit')}
          </Button>
        </div>
      </div>
    </div>
  );
};
