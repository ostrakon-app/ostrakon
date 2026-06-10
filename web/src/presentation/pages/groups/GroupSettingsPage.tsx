import { ChevronLeft, Folder } from 'lucide-react';
import React, { useState, useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams, useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { AVAILABLE_COLORS } from '../../../shared/constants/config';
import { Button } from '../../components/ui/Button';
import { useConfirm } from '../../hooks/useConfirm';
import { useGroup, useUpdateGroup, useDeleteGroup } from '../../hooks/useGroups';

export const GroupSettingsPage: React.FC = () => {
  const { t } = useTranslation('triggers');
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { confirm } = useConfirm();

  const { data: group, isLoading: isFetching } = useGroup(id || '');
  const updateMutation = useUpdateGroup();
  const deleteMutation = useDeleteGroup();

  const [name, setName] = useState('');
  const [color, setColor] = useState<string>(AVAILABLE_COLORS[0].hex);

  useEffect(() => {
    if (group) {
      setName(group.name);
      setColor(group.color);
    }
  }, [group]);

  const isDirty = group ? name !== group.name || color !== group.color : false;
  const canSubmit = isDirty && name.trim().length > 0 && !updateMutation.isPending;

  const handleSubmit = async () => {
    if (!id || !canSubmit) return;
    try {
      await updateMutation.mutateAsync({ id, data: { name: name.trim(), color } });
      toast.success(t('groups.settings.save'));
    } catch {
      toast.error(t('groups.settings.save'));
    }
  };

  const handleCancel = () => {
    navigate(`/group/${id}`);
  };

  const handleDelete = async () => {
    if (!id) return;
    const confirmed = await confirm({
      title: t('groups.settings.danger.title'),
      message: t('groups.settings.danger.deleteConfirm'),
      confirmText: t('groups.settings.danger.delete'),
      cancelText: t('groups.settings.cancel'),
      variant: 'danger',
    });
    if (!confirmed) return;
    try {
      await deleteMutation.mutateAsync(id);
      navigate('/dashboard');
    } catch {
      toast.error(t('groups.settings.danger.delete'));
    }
  };

  if (isFetching) {
    return (
      <div className="flex h-full items-center justify-center">
        <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-text-primary" />
      </div>
    );
  }

  return (
    <div className="flex h-full overflow-hidden">

      {/* Sidebar */}
      <aside className="hidden md:flex flex-col w-64 shrink-0 border-r border-border overflow-y-auto">
        <div className="p-4 space-y-4">
          <div className="px-3 py-2">
            <h2 className="text-lg font-bold text-text-primary">
              {t('groups.settings.title')}
            </h2>
            <p className="text-xs text-text-muted truncate">{name}</p>
          </div>

          <button
            onClick={handleCancel}
            className="flex items-center gap-2 px-3 py-2 w-full rounded-md text-sm text-text-secondary hover:text-text-primary hover:bg-surface-hover transition-colors"
          >
            <ChevronLeft className="w-4 h-4" />
            {t('groups.details.title')}
          </button>
        </div>
      </aside>

      {/* Content */}
      <main className="flex-1 overflow-y-auto min-h-0">

        {/* Sticky save bar */}
        <div className="sticky top-0 z-10 flex items-center justify-between px-6 py-3 border-b border-border bg-background/90 backdrop-blur-sm">
          <button
            onClick={handleCancel}
            className="md:hidden flex items-center gap-1 text-text-secondary hover:text-text-primary transition-colors"
          >
            <ChevronLeft className="w-4 h-4" />
          </button>
          <div className="flex items-center gap-2 ml-auto">
            <Button variant="ghost" className="!py-1.5 px-3 text-sm" onClick={handleCancel}>
              {t('groups.settings.cancel')}
            </Button>
            <Button
              variant="primary"
              className="!py-1.5 px-3 text-sm"
              onClick={handleSubmit}
              isLoading={updateMutation.isPending}
              disabled={!canSubmit}
            >
              {t('groups.settings.save')}
            </Button>
          </div>
        </div>

        <div className="max-w-3xl mx-auto p-6 space-y-10">

          {/* General */}
          <section id="general" className="scroll-mt-16">
            <div className="mb-6">
              <h1 className="text-2xl font-bold text-text-primary font-display">
                {t('groups.settings.general.title')}
              </h1>
              <p className="text-text-secondary text-sm mt-1">
                {t('groups.settings.general.subtitle')}
              </p>
            </div>

            <div className="rounded-xl border border-border bg-surface p-5 space-y-4">
              <div className="flex items-start justify-between gap-3">
                <p className="text-text-muted text-xs uppercase tracking-wider font-medium font-sans">
                  {t('groups.settings.general.title')}
                </p>
                <span
                  className="size-10 rounded-lg flex items-center justify-center text-white shrink-0"
                  style={{ backgroundColor: color }}
                >
                  <Folder className="w-5 h-5" />
                </span>
              </div>

              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                <label className="flex flex-col gap-2">
                  <p className="text-text-secondary text-sm font-medium leading-normal font-sans">
                    {t('groups.create.name')}
                  </p>
                  <input
                    className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-12 placeholder:text-text-secondary px-4 text-base"
                    placeholder={t('groups.create.namePlaceholder')}
                    autoFocus
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                  />
                </label>

                <label className="flex flex-col gap-2">
                  <p className="text-text-secondary text-sm font-medium leading-normal font-sans">
                    {t('groups.create.color')}
                  </p>
                  <div className="flex flex-wrap gap-3">
                    {AVAILABLE_COLORS.map((c) => (
                      <label key={c.hex} className="size-10 rounded-full cursor-pointer relative">
                        <input
                          className="peer sr-only"
                          name="color-identifier"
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
                </label>
              </div>
            </div>
          </section>

          {/* Danger Zone */}
          <section id="danger" className="scroll-mt-16">
            <div className="mb-6">
              <h1 className="text-2xl font-bold text-error font-display">
                {t('groups.settings.danger.title')}
              </h1>
              <p className="text-text-secondary text-sm mt-1">
                {t('groups.settings.danger.deleteDescription')}
              </p>
            </div>
            <div className="rounded-xl border border-error/30 bg-error/5 p-5">
              <div className="flex items-center justify-between">
                <p className="text-error/80 text-sm font-sans">
                  {t('groups.settings.danger.deleteDescription')}
                </p>
                <Button variant="danger" onClick={handleDelete} isLoading={deleteMutation.isPending}>
                  {t('groups.settings.danger.delete')}
                </Button>
              </div>
            </div>
          </section>

        </div>
      </main>
    </div>
  );
};
