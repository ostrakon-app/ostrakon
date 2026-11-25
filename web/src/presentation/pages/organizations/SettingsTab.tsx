import { LogOut, Trash2 } from 'lucide-react';
import React, { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { Button, ColorPicker, ConfirmDialog } from '@/presentation/components/ui';
import { AVAILABLE_COLORS } from '@/shared/constants/config';
import { Tenant, TenantRole, UpdateTenantRequest } from '../../../domain/entities/Tenant';
import type { HttpError } from '../../../infrastructure/api/httpClient';
import { useDeleteTenant, useLeaveTenant, useUpdateTenant } from '../../hooks/useTenants';
import { RoleBadge } from './RoleBadge';
import { isAdmin } from './roles';

interface SettingsTabProps {
  tenantId: string;
  tenant: Tenant;
  role: TenantRole;
}

const SECTIONS = [
  { id: 'general', labelKey: 'settings.general' },
  { id: 'membership', labelKey: 'settings.membership' },
  { id: 'danger', labelKey: 'settings.danger' },
] as const;

export const SettingsTab: React.FC<SettingsTabProps> = ({ tenantId, tenant, role }) => {
  const { t } = useTranslation('organizations');
  const navigate = useNavigate();
  const updateTenant = useUpdateTenant();
  const deleteTenant = useDeleteTenant();
  const leaveTenant = useLeaveTenant();

  const [name, setName] = useState(tenant.name);
  const [description, setDescription] = useState(tenant.description ?? '');
  const [color, setColor] = useState(tenant.color ?? '');
  const [confirmLeave, setConfirmLeave] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  // Trigger names that block transferring the triggers to the owner (409).
  const [conflictNames, setConflictNames] = useState<string[] | null>(null);

  // Keep the form in sync when the tenant is renamed elsewhere or after a save
  // refetch. Only resets when the server values actually change, so in-flight
  // edits are not clobbered by background refetches.
  useEffect(() => {
    setName(tenant.name);
    setDescription(tenant.description ?? '');
    setColor(tenant.color ?? '');
  }, [tenant.name, tenant.description, tenant.color]);

  const canManage = isAdmin(role);
  const owner = role === 'owner';

  const colorOptions = useMemo(
    () =>
      AVAILABLE_COLORS.map((option) => ({
        value: option.hex,
        label: t(`settings.colors.${option.name.toLowerCase()}`),
        hex: option.hex,
      })),
    [t],
  );

  const sections = SECTIONS.filter((section) => section.id !== 'danger' || owner);

  const scrollTo = (sectionId: string) => {
    document
      .getElementById(`org-settings-${sectionId}`)
      ?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  };

  const handleSave = async () => {
    if (!name.trim()) return;
    const data: UpdateTenantRequest = { name: name.trim(), description };
    // Omitting the colour leaves it untouched; an empty string clears it.
    if (color !== (tenant.color ?? '')) data.color = color;
    try {
      await updateTenant.mutateAsync({ tenantId, data });
      toast.success(t('settings.saveSuccess'));
    } catch {
      toast.error(t('settings.saveError'));
    }
  };

  const handleLeave = async () => {
    try {
      await leaveTenant.mutateAsync(tenantId);
      toast.success(t('settings.leaveSuccess'));
      navigate('/orgs');
    } catch {
      toast.error(t('settings.leaveError'));
    } finally {
      setConfirmLeave(false);
    }
  };

  const handleDelete = async () => {
    try {
      await deleteTenant.mutateAsync({ tenantId, data: { transferTriggers: true } });
      toast.success(t('settings.deleteSuccess'));
      setConfirmDelete(false);
      navigate('/orgs');
    } catch (error) {
      const { status, data } = error as HttpError;
      if (status === 409 && data?.error === 'trigger_name_conflict' && Array.isArray(data.names)) {
        // Keep the dialog open: it explains what to rename.
        setConflictNames(data.names.map(String));
        return;
      }
      toast.error(t('settings.deleteError'));
      setConfirmDelete(false);
    }
  };

  const handleDeleteOpenChange = (open: boolean) => {
    setConfirmDelete(open);
    if (!open) setConflictNames(null);
  };

  // "Transfer triggers" has no counterpart in the design and is not part of
  // saving the organization, so it was removed for fidelity. The API endpoint
  // still exists and belongs on a trigger-level action.
  return (
    <div className="flex flex-wrap items-start gap-7">
      <nav
        aria-label={t('settings.navLabel')}
        className="sticky top-16 flex w-44 shrink-0 flex-col gap-0.5"
      >
        {sections.map((section) => (
          <button
            key={section.id}
            type="button"
            onClick={() => scrollTo(section.id)}
            className={`flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-left text-sm font-medium transition-colors outline-none hover:bg-surface-hover focus-visible:ring-2 focus-visible:ring-primary ${
              section.id === 'danger'
                ? 'text-error'
                : 'text-text-secondary hover:text-text-primary'
            }`}
          >
            {t(section.labelKey)}
          </button>
        ))}
      </nav>

      <div className="flex min-w-[300px] max-w-[720px] flex-1 flex-col gap-5">
        <section id="org-settings-general" className="scroll-mt-20">
          <h2 className="mb-2 text-xs uppercase tracking-widest text-text-secondary">{t('settings.general')}</h2>
          <div className="flex flex-col gap-4 rounded-lg border border-border bg-surface p-4">
            <label className="flex flex-col gap-1.5">
              <span className="text-sm font-medium text-text-primary">{t('settings.name')}</span>
              <input
                value={name}
                onChange={(event) => setName(event.target.value)}
                disabled={!canManage}
                className="rounded-md border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary disabled:opacity-50"
              />
            </label>
            <label className="flex flex-col gap-1.5">
              <span className="text-sm font-medium text-text-primary">{t('settings.description')}</span>
              <input
                value={description}
                onChange={(event) => setDescription(event.target.value)}
                disabled={!canManage}
                className="rounded-md border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary disabled:opacity-50"
              />
            </label>
            <div className="flex flex-col gap-1.5">
              <span className="text-sm font-medium text-text-primary">{t('settings.color')}</span>
              {/* A disabled fieldset disables the picker's buttons for read-only roles. */}
              <fieldset disabled={!canManage} className="m-0 min-w-0 border-0 p-0">
                <div className="flex flex-wrap items-center gap-3">
                  <ColorPicker colors={colorOptions} value={color} onChange={setColor} />
                  {color && (
                    <Button variant="outline" onClick={() => setColor('')}>
                      {t('settings.clearColor')}
                    </Button>
                  )}
                </div>
              </fieldset>
            </div>
            <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-3">
              <span className="text-sm text-text-secondary">{t('settings.tenantId')}</span>
              <span className="break-all font-mono text-xs text-text-primary">{tenantId}</span>
            </div>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <span className="text-sm text-text-secondary">{t('settings.slug')}</span>
              <span className="font-mono text-xs text-text-primary">{tenant.slug}</span>
            </div>
            {canManage && (
              // The API requires an explicit PATCH, so the General card keeps
              // its Save button even though the design shows none.
              <div className="flex justify-end border-t border-border pt-3">
                <Button variant="primary" onClick={() => void handleSave()} isLoading={updateTenant.isPending}>
                  {t('settings.save')}
                </Button>
              </div>
            )}
          </div>
        </section>

        <section id="org-settings-membership" className="scroll-mt-20">
          <h2 className="mb-2 text-xs uppercase tracking-widest text-text-secondary">{t('settings.membership')}</h2>
          <div className="flex flex-wrap items-center gap-3 rounded-lg border border-border bg-surface p-4">
            <p className="flex min-w-[200px] flex-1 items-center gap-2 text-sm text-text-secondary">
              <span>{t('settings.yourRole')}</span>
              <RoleBadge role={role} />
            </p>
            {owner ? (
              <span className="text-sm text-text-secondary">{t('settings.ownerCannotLeave')}</span>
            ) : (
              <Button variant="outline" icon={<LogOut className="h-4 w-4" />} onClick={() => setConfirmLeave(true)}>
                {t('settings.leave')}
              </Button>
            )}
          </div>
        </section>

        {owner && (
          <section id="org-settings-danger" className="scroll-mt-20">
            <h2 className="mb-2 text-xs uppercase tracking-widest text-text-secondary">{t('settings.danger')}</h2>
            <div className="flex flex-wrap items-center gap-3 rounded-lg border border-error bg-surface p-4">
              <p className="min-w-[200px] flex-1 text-sm text-error">{t('settings.deleteConsequence')}</p>
              <Button variant="destructive" icon={<Trash2 className="h-4 w-4" />} onClick={() => setConfirmDelete(true)}>
                {t('settings.delete')}
              </Button>
            </div>
          </section>
        )}
      </div>

      <ConfirmDialog
        open={confirmLeave}
        onOpenChange={setConfirmLeave}
        title={t('settings.leaveTitle')}
        consequence={t('settings.leaveConsequence')}
        confirmLabel={t('settings.leave')}
        onConfirm={() => void handleLeave()}
        isLoading={leaveTenant.isPending}
      />

      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={handleDeleteOpenChange}
        title={t('settings.deleteTitle')}
        consequence={
          conflictNames
            ? t('settings.deleteNameConflict', { names: conflictNames.join(', ') })
            : t('settings.deleteConsequence')
        }
        confirmLabel={t('settings.deleteConfirm')}
        onConfirm={() => void handleDelete()}
        isLoading={deleteTenant.isPending}
      />
    </div>
  );
};
